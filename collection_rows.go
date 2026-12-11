package main

import (
	"math"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function/stdlib"
	"github.com/zclconf/go-cty/cty/set"
)

// Rows follow Terraform's tuple order or, for values(object), its key order.
// A required row survives every successful evaluation. An optional row makes
// the positions of all later rows uncertain, even when they must survive.
type collectionRow struct {
	body      alternativeResults
	required  bool
	unordered bool // iteration over a partially known set cannot establish this position
}
type orderedRows []collectionRow

func (rows orderedRows) at(index int64) (alternativeResults, bool) {
	for i, row := range rows {
		if !row.required || row.unordered {
			break
		}

		if int64(i) == index {
			return row.body, true
		}
	}

	return alternativeResults{}, false
}

// Tuple construction preserves source order. A singleton needs no ordering
// evidence, but an optional member can still change its cardinality.
func (rows orderedRows) tupleResult(guaranteed bool) alternativeResults {
	result := singleResult(cty.DynamicVal, guaranteed)
	result.sequence = rows

	values := make([]cty.Value, 0, len(rows))
	for _, row := range rows {
		v := row.body.value()
		if !row.required || row.unordered && len(rows) > 1 || !v.IsWhollyKnown() || v.ContainsMarked() {
			return result
		}

		values = append(values, v)
	}

	result.values[0] = cty.TupleVal(values)

	return result
}

func (input alternativeResults) exactSequenceValue() (cty.Value, bool) {
	v := input.value()

	return v, knownCollection(v) && (v.Type().IsListType() || v.Type().IsTupleType()) && v.IsWhollyKnown() && !v.ContainsMarked()
}

func (rows orderedRows) possibleElements() []cty.Value {
	var elements []cty.Value
	for _, row := range rows {
		elements = append(elements, row.body.values...)
	}

	return elements
}

func (rows orderedRows) shape(span hcl.Range) shape {
	if rows == nil {
		return shape{}
	}

	result := shape{elements: []sourceExpr{}, restricted: true}

	for _, row := range rows {
		result.partialElements = result.partialElements || row.unordered

		if !row.required {
			result.partialElements = true

			continue
		}

		appendElement(&result, row.body.source(span))
	}

	return result
}

// values preserves the object members, including marks on their payloads.
func (input alternativeResults) objectValues() alternativeResults {
	if len(input.values) == 0 {
		return input
	}

	if input.objectRows != nil {
		result := singleResult(cty.DynamicVal, input.guaranteed)
		result.sequence = input.objectRows

		return result
	}

	value := input.value()
	if !knownCollection(value) || !value.Type().IsObjectType() && !value.Type().IsMapType() {
		return singleResult(cty.DynamicVal, false)
	}

	if len(input.children) > 0 {
		result := singleResult(cty.DynamicVal, input.guaranteed)
		result.sequence = orderedRows{}

		for key := range value.Elements() {
			child := input.traverse(hcl.Traversal{hcl.TraverseIndex{Key: key}})
			result.sequence = append(result.sequence, collectionRow{body: child, required: true})
		}

		return result
	}

	list, err := stdlib.ValuesFunc.Call([]cty.Value{value})
	if err != nil {
		return singleResult(cty.DynamicVal, false)
	}

	return singleResult(list, input.guaranteed)
}

func (input alternativeResults) onlyElement() alternativeResults {
	if len(input.values) == 0 {
		return input
	}

	if input.sequence != nil {
		if len(input.sequence) == 1 && input.sequence[0].required {
			child := input.sequence[0].body
			child.guaranteed = child.guaranteed && input.guaranteed

			return child
		}

		return singleResult(cty.DynamicVal, false)
	}

	for _, value := range input.values {
		if !knownCollection(value) || (!value.Type().IsTupleType() && !value.Type().IsListType()) || value.LengthInt() != 1 {
			return singleResult(cty.DynamicVal, false)
		}
	}

	return input.traverse(hcl.Traversal{hcl.TraverseIndex{Key: cty.Zero}})
}

func (input alternativeResults) sequenceRows() orderedRows {
	if input.sequence != nil {
		return input.sequence
	}
	// Recover the position across successful tuple or list alternatives. A
	// constructor can also retain extra evidence for a single child.
	if !input.hasChoices() {
		return nil
	}

	for _, value := range input.values {
		if !value.Type().IsTupleType() && !value.Type().IsListType() {
			return nil
		}
	}

	return orderedRows{}.appendInput(input)
}

// concat preserves each operand's order. A position is mandatory only when
// it occurs in every possible input.
func (rows orderedRows) appendInput(input alternativeResults) orderedRows {
	if input.sequence != nil {
		return append(rows, input.sequence...)
	}

	if len(input.values) == 0 {
		return nil
	}

	shortest, longest := math.MaxInt, 0

	for _, value := range input.values {
		if !knownCollection(value) {
			return nil
		}

		length := value.LengthInt()
		shortest, longest = min(shortest, length), max(longest, length)
	}

	for i := range longest {
		step := hcl.Traversal{hcl.TraverseIndex{Key: cty.NumberIntVal(int64(i))}}
		rows = append(rows, collectionRow{body: input.traverse(step), required: i < shortest})
	}

	return rows
}

// coalescelist evaluates and type-checks all arguments, then returns the
// first nonempty list or tuple with its element types intact.
func (reader expressionReader) coalesceLists(args []hclsyntax.Expression) alternativeResults {
	result := alternativeResults{guaranteed: true}
	reachable := true

	var selected *alternativeResults

	for _, arg := range args {
		input := reader.alternative(arg)
		if len(input.values) == 0 {
			return input
		}

		result.guaranteed = result.guaranteed && input.guaranteed
		maySkip := false

		for _, value := range input.values {
			typ := value.Type()
			if value.IsMarked() || !value.IsKnown() || (!typ.IsListType() && !typ.IsTupleType()) {
				return singleResult(cty.DynamicVal, false)
			}

			if value.IsNull() || value.LengthInt() == 0 {
				maySkip = true
			} else if reachable {
				result.values = append(result.values, value)
			}
		}

		if reachable && !maySkip && len(result.values) == len(input.values) {
			selected = &input
		}

		reachable = reachable && maySkip
	}

	result.guaranteed = result.guaranteed && !reachable
	if selected != nil {
		selected.guaranteed = result.guaranteed

		return *selected
	}

	return result
}

// A partial set has no observable positions. Known members common to every
// alternative must survive, while unknown members can coalesce. Preserve the
// resulting length interval separately from the mandatory rows.
func unorderedSetSequence(sets []cty.Value, guaranteed bool) (alternativeResults, bool) {
	typ := sets[0].Type()
	if !typ.IsSetType() {
		return alternativeResults{}, false
	}

	elem := typ.ElementType()
	possible, required := cty.NewValueSet(elem), cty.NewValueSet(elem)

	var extras orderedRows

	minimum, maximum := math.MaxInt, 0

	for i, set := range sets {
		if !knownCollection(set) || !set.Type().Equals(typ) || set.ContainsMarked() {
			return alternativeResults{}, false
		}

		members := cty.NewValueSet(elem)

		for _, value := range set.Elements() {
			if value.IsWhollyKnown() {
				members.Add(value)
			} else {
				extras = append(extras, collectionRow{body: singleResult(value, true), unordered: true})
			}
		}

		if i == 0 {
			required = members
		} else {
			required = required.Intersection(members)
		}

		possible = possible.Union(members)

		lower := members.Length()
		if set.LengthInt() > 0 {
			lower = max(lower, 1)
		}

		minimum, maximum = min(minimum, lower), max(maximum, set.LengthInt())
	}

	list := cty.UnknownVal(cty.List(elem)).Refine().NotNull().CollectionLengthLowerBound(minimum).CollectionLengthUpperBound(maximum).NewValue()
	result := singleResult(list, guaranteed)

	result.sequence = extras
	for _, member := range possible.Values() {
		result.sequence = append(result.sequence, collectionRow{required: required.Has(member), unordered: true, body: singleResult(member, true)})
	}

	return result, true
}

// Compare the original typed rows without the element coercion a Terraform
// set would perform. A duplicate at this common source needs only one visit.
type rowEquality struct{}

func (rowEquality) Hash(row cty.Value) int                { return row.Hash() }
func (rowEquality) Equivalent(left, right cty.Value) bool { return left.RawEquals(right) }
func (rowEquality) SameRules(other set.Rules[cty.Value]) bool {
	_, same := other.(rowEquality)

	return same
}

// Retain independently located rows. A row present in every successful tuple
// can also be visited by a list or set conversion, without giving it a
// position or changing the length used by an index or tuple conversion.
func (input alternativeResults) addCommonRows(reader expressionReader, rows *shape, span hcl.Range) {
	if len(input.values) <= 1 {
		return
	}

	for _, value := range input.values {
		if (!value.Type().IsListType() && !value.Type().IsTupleType()) || !knownCollection(value) || !value.IsWhollyKnown() || value.ContainsMarked() {
			return
		}
	}

	equality := rowEquality{}

	shared := set.NewSetFromSlice(equality, input.values[0].AsValueSlice())
	for _, value := range input.values[1:] {
		shared = shared.Intersection(set.NewSetFromSlice(equality, value.AsValueSlice()))
	}

	for row := range rows.allElements {
		known, ok := row.value(reader)
		if !ok || !known.IsWhollyKnown() || known.ContainsMarked() {
			// Generated rows at this same use share the diagnostic location.
			// An authored row at a different location might already own it.
			if row.expr == nil || row.expr.Range() != span {
				return
			}

			continue
		}

		shared.Remove(known)
	}

	for _, value := range shared.Values() {
		rows.unindexedElements = append(rows.unindexedElements, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(value, span)}})
	}
}
