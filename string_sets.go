package main

import (
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

// Both bounds contain only public, non-null strings. A name outside possible
// is absent on every successful evaluation. Neither bound implies an index.
type stringMembership struct {
	required cty.ValueSet
	possible cty.ValueSet
}

func emptyMembership() stringMembership {
	return stringMembership{cty.NewValueSet(cty.String), cty.NewValueSet(cty.String)}
}

func (members stringMembership) combine(other stringMembership, operation string) stringMembership {
	switch operation {
	case "setunion":
		return stringMembership{members.required.Union(other.required), members.possible.Union(other.possible)}
	case "setintersection":
		return stringMembership{members.required.Intersection(other.required), members.possible.Intersection(other.possible)}
	default: // An element survives subtraction only if the other operand cannot contain it.
		return stringMembership{members.required.Subtract(other.possible), members.possible.Subtract(other.required)}
	}
}

func publicString(v cty.Value) bool {
	return v.Type() == cty.String && v.IsKnown() && !v.IsNull() && !v.IsMarked()
}

func (input alternativeResults) membership() (stringMembership, bool) {
	if input.stringSet != nil {
		return *input.stringSet, true
	}

	if input.sequence != nil {
		return rowMembership(input.sequence)
	}

	bounds := emptyMembership()

	for i, value := range input.values {
		typ := value.Type()
		if !knownCollection(value) || !stringCollectionType(typ) {
			return bounds, false
		}

		names := cty.NewValueSet(cty.String)

		for _, name := range value.Elements() {
			if !publicString(name) {
				return bounds, false
			}

			names.Add(name)
			bounds.possible.Add(name)
		}

		if i == 0 {
			bounds.required = names
		} else {
			bounds.required = bounds.required.Intersection(names)
		}
	}

	return bounds, len(input.values) > 0
}

// Empty typed collections still participate in Terraform's element coercion.
func stringCollectionType(typ cty.Type) bool {
	if typ.IsTupleType() {
		return true
	}

	return (typ.IsListType() || typ.IsSetType()) && (typ.ElementType() == cty.String || typ.ElementType() == cty.DynamicPseudoType)
}

// A typed empty operand contributes no members, but its element type must
// still unify with a string supplied by another operand on every path.
func emptyUnifiesWithString(value cty.Value) bool {
	typ := value.Type()
	if (!typ.IsSetType() && !typ.IsListType()) || !knownCollection(value) || value.LengthInt() != 0 {
		return false
	}

	unified, _ := convert.UnifyUnsafe([]cty.Type{cty.String, typ.ElementType()})

	return unified == cty.String
}

func rowMembership(rows orderedRows) (stringMembership, bool) {
	bounds := emptyMembership()

	for _, row := range rows {
		for _, name := range row.body.values {
			if !publicString(name) {
				return bounds, false
			}

			bounds.possible.Add(name)
		}

		if row.required && len(row.body.values) != 0 {
			first := row.body.values[0]
			if !slices.ContainsFunc(row.body.values, func(name cty.Value) bool { return !name.RawEquals(first) }) {
				bounds.required.Add(first)
			}
		}
	}

	return bounds, true
}

func (members stringMembership) rows(sorted bool) orderedRows {
	names := members.possible.Values()
	slices.SortFunc(names, func(a, b cty.Value) int { return strings.Compare(a.AsString(), b.AsString()) })

	rows := make(orderedRows, 0, len(names))
	for _, name := range names {
		rows = append(rows, collectionRow{body: singleResult(name, true), required: members.required.Has(name), unordered: !sorted})
	}

	return rows
}

func (reader expressionReader) stringSetCall(call *hclsyntax.FunctionCallExpr) alternativeResults {
	unknown := singleResult(cty.DynamicVal, false)

	name := strings.TrimPrefix(call.Name, "core::")
	if marked, unavailable := reader.inputProtection(call); marked || unavailable || reader.protectedLookup(call) {
		return unknown
	}

	return reader.withCollectionOperands(call, func(args []alternativeResults, guaranteed bool) alternativeResults {
		result := combineStringSets(name, args, guaranteed)
		if result.stringSet == nil && name == "toset" && len(args) == 1 {
			if rows := args[0].sequenceRows(); rows != nil {
				if set, ok := rows.homogeneousSet(); ok {
					return singleResult(set, guaranteed)
				}
			}
			// An unknown member prevents finite membership bounds, but a
			// safe element conversion still establishes a successful set.
			if set, ok := reader.value(call); ok && partialSet(set) && !set.ContainsMarked() &&
				(typeConstraint{typ: set.Type()}).acceptsInput(args[0], true) {
				return singleResult(set, guaranteed)
			}
		}

		return result
	})
}

// A fixed homogeneous sequence converts to a set without coercion. A
// varying member contributes an unknown of its public type; it can coalesce
// with any matching member, but a nonempty input still gives a nonempty set.
func (rows orderedRows) homogeneousSet() (cty.Value, bool) {
	element := cty.NilType

	values := make([]cty.Value, 0, len(rows))
	for _, row := range rows {
		if !row.required || len(row.body.values) == 0 {
			return cty.NilVal, false
		}

		for _, possible := range row.body.values {
			if element == cty.NilType {
				element = possible.Type()
			}

			if element.HasDynamicTypes() || !possible.Type().Equals(element) {
				return cty.NilVal, false
			}
		}

		value, ok := row.body.operand(element)
		if !ok {
			return cty.NilVal, false
		}

		values = append(values, value)
	}

	if len(values) == 0 {
		return cty.NilVal, false
	}

	return cty.SetVal(values), true
}

func combineStringSets(name string, args []alternativeResults, guaranteed bool) alternativeResults {
	unknown := singleResult(cty.DynamicVal, false)
	if len(args) == 0 || (name == "setsubtract" && len(args) != 2) || (name == "toset" && len(args) != 1) {
		return unknown
	}

	var (
		members                stringMembership
		needsString, hasString bool
	)

	for i, input := range args {
		guaranteed = guaranteed && input.guaranteed
		operand, valid := input.membership()

		if !valid {
			if !emptyUnifiesWithString(input.value()) {
				return unknown
			}

			operand = emptyMembership()
			needsString = true
		}

		hasString = hasString || operand.required.Length() > 0

		if i == 0 {
			members = operand
		} else {
			members = members.combine(operand, name)
		}
	}

	if needsString && !hasString {
		return unknown
	}

	return members.result(cty.Set(cty.String), guaranteed)
}

// The same membership bounds constrain the collection's cardinality for
// every consumer of its cty value, including length after tolist or sort.
func (members stringMembership) result(typ cty.Type, guaranteed bool) alternativeResults {
	value := cty.UnknownVal(typ).Refine().NotNull().
		CollectionLengthLowerBound(members.required.Length()).
		CollectionLengthUpperBound(members.possible.Length()).NewValue()
	result := singleResult(value, guaranteed)
	result.stringSet = &members

	return result
}

// Preserve uniqueness only for a sequence obtained from a set. Sorting an
// arbitrary list may retain multiple occurrences of the same string.
func (reader expressionReader) stringSetList(call *hclsyntax.FunctionCallExpr) alternativeResults {
	if len(call.Args) != 1 {
		return singleResult(cty.DynamicVal, false)
	}

	input := reader.alternative(call.Args[0])
	if input.stringSet == nil {
		if v, ok := input.exactSequenceValue(); ok && strings.TrimPrefix(call.Name, "core::") == "tolist" {
			list, err := convert.Convert(v, cty.List(cty.DynamicPseudoType))
			if err != nil {
				return alternativeResults{}
			}

			return singleResult(list, input.guaranteed)
		}

		return singleResult(cty.DynamicVal, false)
	}

	result := input.stringSet.result(cty.List(cty.String), input.guaranteed)
	result.sequence = input.stringSet.rows(strings.TrimPrefix(call.Name, "core::") == "sort")

	return result
}

// contains compares values without coercing its needle. Its result is a
// non-null Boolean on the domain of non-null tuples, lists and sets, even if
// the collection or needle is only known by type.
func (reader expressionReader) containsResult(collection, needle hclsyntax.Expression) alternativeResults {
	input := reader.alternative(collection)
	item := reader.alternative(needle)

	if len(input.values) == 0 || len(item.values) == 0 {
		return alternativeResults{}
	}

	guaranteed := input.guaranteed && item.guaranteed
	for _, value := range input.values {
		typ := value.Type()
		guaranteed = guaranteed && !value.IsMarked() && value.Range().DefinitelyNotNull() &&
			(typ.IsSetType() || typ.IsListType() || typ.IsTupleType())
	}

	result := cty.UnknownVal(cty.Bool).RefineNotNull()

	if name := item.value(); input.stringSet != nil && publicString(name) {
		if input.stringSet.required.Has(name) {
			result = cty.True
		} else if !input.stringSet.possible.Has(name) {
			result = cty.False
		}
	} else if needle := item.value(); needle.IsWhollyKnown() && !needle.ContainsMarked() {
		for _, row := range input.sequence {
			if row.required && len(row.body.values) != 0 && !slices.ContainsFunc(row.body.values, func(value cty.Value) bool { return !value.RawEquals(needle) }) {
				result = cty.True

				break
			}
		}
	}

	return singleResult(result, guaranteed)
}
