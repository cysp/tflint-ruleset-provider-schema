package main

import (
	"math"
	"slices"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"github.com/zclconf/go-cty/cty/gocty"
)

// Use a public operand or its declared type. A conversion accepted for an
// unknown value may still fail when bound (for example, string to Boolean).
func (input alternativeResults) operand(typ cty.Type) (cty.Value, bool) {
	result := cty.NilVal
	safe, nonNull := true, true

	for _, value := range input.values {
		if value.ContainsMarked() {
			value = opaqueValue(value)
		}

		converted, err := convert.Convert(value, typ)
		if err != nil {
			safe = false

			continue
		}

		safe = safe && (value.IsWhollyKnown() || typ == cty.DynamicPseudoType || value.Type().Equals(typ) || convert.GetConversion(value.Type(), typ) != nil)
		nonNull = nonNull && converted.Range().DefinitelyNotNull()

		switch {
		case result == cty.NilVal:
			result = converted
		case !result.RawEquals(converted):
			result = cty.UnknownVal(typ)
		}
	}

	if result != cty.NilVal && !result.IsKnown() && nonNull {
		result = result.RefineNotNull()
	}

	return result, safe && result != cty.NilVal
}

// HCL converts operands before it applies short-circuiting. Boolean operators
// are total on their accepted argument domain. Arithmetic can still fail for
// particular numbers, so an unknown numeric result alone cannot prove success.
func (reader expressionReader) operatorResult(operation *hclsyntax.Operation, operands ...hclsyntax.Expression) alternativeResults {
	params := operation.Impl.Params()
	values := make([]cty.Value, len(operands))
	total, known := true, true
	canConvert := true
	controls := false

	for i, expr := range operands {
		input := reader.alternative(expr)
		// Type conversion is eager even on a short-circuited operand.
		v, safe := input.operand(params[i].Type)
		if v == cty.NilVal {
			return alternativeResults{}
		}

		values[i] = v
		canConvert = canConvert && safe
		total = total && input.guaranteed && (params[i].AllowNull || v.Range().DefinitelyNotNull())
		known = known && v.IsWhollyKnown()

		if operation.ShortCircuit != nil && input.guaranteed && v.IsKnown() && !v.IsNull() && v.True() == (operation == hclsyntax.OpLogicalOr) {
			controls = true
		}
	}

	if controls && canConvert {
		return singleResult(cty.BoolVal(operation == hclsyntax.OpLogicalOr), true)
	}

	if known || operation.Type == cty.Bool {
		value, err := operation.Impl.Call(values)
		if err != nil {
			return alternativeResults{}
		}

		return singleResult(refineComparison(operation, values, value), total && canConvert)
	}

	return singleResult(cty.UnknownVal(operation.Type).RefineNotNull(), false)
}

// Ordered comparisons are monotone. Evaluating both extremal pairs also
// resolves inclusive boundaries that cty's unknown-number comparison leaves
// open (for example, length >= 1 for a set with one mandatory member).
func refineComparison(operation *hclsyntax.Operation, operands []cty.Value, value cty.Value) cty.Value {
	if value.IsKnown() {
		return value
	}

	switch operation {
	case hclsyntax.OpLessThan, hclsyntax.OpLessThanOrEqual, hclsyntax.OpGreaterThan, hclsyntax.OpGreaterThanOrEqual:
	default:
		return value
	}

	left, right := operands[0].Range(), operands[1].Range()
	lowerLeft, _ := left.NumberLowerBound()
	upperLeft, _ := left.NumberUpperBound()
	lowerRight, _ := right.NumberLowerBound()
	upperRight, _ := right.NumberUpperBound()
	low, lowErr := operation.Impl.Call([]cty.Value{lowerLeft, upperRight})
	high, highErr := operation.Impl.Call([]cty.Value{upperLeft, lowerRight})

	if lowErr == nil && highErr == nil && low.IsKnown() && low.RawEquals(high) {
		return low
	}

	return value
}

// Length is defined for a non-null string or collection independently of
// whether its elements are bound. Primitive conversions use cty's domain.
func (input alternativeResults) unaryCall(name string) alternativeResults {
	switch name {
	case "values":
		return input.objectValues()
	case "one":
		return input.onlyElement()
	case "flatten":
		return input.flattened()
	case "length":
		if input.stringSet != nil || input.sequence != nil && input.value().Type().IsListType() {
			return singleResult(input.value().Length(), input.guaranteed)
		}

		if length, ok := input.collectionLength(); ok {
			return singleResult(length, input.guaranteed)
		}

		for _, value := range input.values {
			if value.IsMarked() || !value.Range().DefinitelyNotNull() || !value.CanIterateElements() && value.Type() != cty.String {
				input.guaranteed = false
			}
		}

		return singleResult(cty.UnknownVal(cty.Number).RefineNotNull(), input.guaranteed && len(input.values) > 0)
	}

	typ := map[string]cty.Type{"tostring": cty.String, "tonumber": cty.Number, "tobool": cty.Bool}[name]
	value, safe := input.operand(typ)

	if value == cty.NilVal {
		return alternativeResults{}
	}

	return singleResult(value, input.guaranteed && safe)
}

// Substring bounds can be negative or beyond the end of the string. They
// must be representable integers even when the string itself is deferred.
func (reader expressionReader) substringResult(args []hclsyntax.Expression) alternativeResults {
	const arity = 3
	if len(args) != arity {
		return singleResult(cty.DynamicVal, false)
	}

	input := reader.alternative(args[0])
	str, safe := input.operand(cty.String)
	guaranteed := input.guaranteed && safe && str.Range().DefinitelyNotNull()

	for _, pos := range args[1:] {
		index := reader.alternative(pos)
		value, safe := index.operand(cty.Number)

		var offset int

		guaranteed = guaranteed && index.guaranteed && safe && value.IsKnown() && !value.IsNull() && gocty.FromCtyValue(value, &offset) == nil
	}

	return singleResult(cty.UnknownVal(cty.String).RefineNotNull(), guaranteed)
}

// A mandatory decisive element fixes the reduction. In its absence, the
// identity holds only when every possible element contributes the identity.
// Terraform first converts the entire argument to list(bool), including
// members that cannot affect the reduction, and treats null elements as false.
func (reader expressionReader) booleanReduction(call *hclsyntax.FunctionCallExpr, anyTrue bool) alternativeResults {
	unknown := singleResult(cty.UnknownVal(cty.Bool).RefineNotNull(), false)
	if len(call.Args) != 1 {
		return unknown
	}

	arg := call.Args[0]
	if marked, unavailable := reader.inputProtection(arg); marked || unavailable || reader.protectedLocalLookup(arg, map[string]bool{}, false) {
		return unknown
	}

	input := reader.alternative(arg)
	// Reduction only consumes membership. Nested selections have already been
	// evaluated under their own ordering requirements by alternative.
	rows := input.sequenceRows()
	if value := input.value(); rows == nil && knownCollection(value) && (value.Type().IsTupleType() || value.Type().IsListType()) {
		rows = orderedRows{}.appendInput(input)
	}

	if rows == nil {
		return unknown
	}

	decisive, possible := false, false

	for _, row := range rows {
		value, safe := row.body.operand(cty.Bool)
		if !safe || slices.ContainsFunc(row.body.values, cty.Value.ContainsMarked) {
			return unknown
		}

		if !value.IsKnown() {
			possible = true

			continue
		}

		if (!value.IsNull() && value.True()) == anyTrue {
			possible = true
			decisive = decisive || row.required
		}
	}

	if decisive || !possible {
		return singleResult(cty.BoolVal(decisive == anyTrue), input.guaranteed)
	}

	return singleResult(unknown.value(), input.guaranteed)
}

// The order and values of elements cannot affect the length of a public
// collection. Distinct successful results may have different cardinalities.
func (input alternativeResults) collectionLength() (cty.Value, bool) {
	if input.sequence != nil && len(input.values) == 1 && input.value().Type() == cty.DynamicPseudoType {
		// Unordered rows can originate from a set whose unknown members
		// coalesce. A surviving member still proves nonemptiness.
		required := 0
		unordered := false

		for _, row := range input.sequence {
			if row.required {
				required++
			}

			unordered = unordered || row.unordered
		}

		if unordered {
			required = min(required, 1)
		}

		return boundedLength(required, len(input.sequence)), true
	}

	lower, upper := math.MaxInt, 0

	for _, value := range input.values {
		if !knownCollection(value) || !value.Length().IsKnown() {
			return cty.NilVal, false
		}

		length := value.LengthInt()
		lower = min(lower, length)
		upper = max(upper, length)
	}

	if lower > upper {
		return cty.NilVal, false
	}

	return boundedLength(lower, upper), true
}

func boundedLength(lower, upper int) cty.Value {
	lo, hi := cty.NumberIntVal(int64(lower)), cty.NumberIntVal(int64(upper))
	if lower == upper {
		return lo
	}

	return cty.UnknownVal(cty.Number).Refine().NotNull().NumberRangeInclusive(lo, hi).NewValue()
}
