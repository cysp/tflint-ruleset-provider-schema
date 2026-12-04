package main

import (
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

func partialSet(value cty.Value) bool {
	return value != cty.NilVal && value.Type().IsSetType() && !value.IsWhollyKnown()
}

// HCL represents the traversal after [*] relative to an anonymous item.
// Static steps can be applied to each possible row without binding a private
// or unresolved selector to a position.
func (reader expressionReader) splatAlternatives(expr *hclsyntax.SplatExpr) alternativeResults {
	var steps hcl.Traversal

	if expr.Each != expr.Item {
		relative, ok := expr.Each.(*hclsyntax.RelativeTraversalExpr)
		if !ok || relative.Source != expr.Item {
			return singleResult(cty.DynamicVal, false)
		}

		steps = relative.Traversal
	}

	input := reader.alternative(expr.Source)
	if value := input.value(); partialSet(value) && knownCollection(value) {
		input.sequence = orderedRows{}
		for _, elem := range value.Elements() {
			input.sequence = append(input.sequence, collectionRow{body: singleResult(elem, true), required: true, unordered: true})
		}
	}

	input.sequence = input.sequenceRows()
	if input.sequence == nil {
		// Let HCL decide whether a scalar becomes a singleton or a null
		// produces an empty tuple. A null list is an evaluation error.
		result := alternativeResults{guaranteed: input.guaranteed}
		projection := *expr

		for _, value := range input.values {
			if value.IsMarked() {
				return singleResult(cty.DynamicVal, false)
			}

			projection.Source = &hclsyntax.LiteralValueExpr{Val: value}

			projected, diags := projection.Value(&hcl.EvalContext{})
			if diags.HasErrors() {
				result.guaranteed = false

				continue
			}

			result.values = append(result.values, projected)
			result.guaranteed = result.guaranteed && value.IsWhollyKnown()
		}

		return result
	}

	result := singleResult(cty.DynamicVal, input.guaranteed)

	result.sequence = make(orderedRows, 0, len(input.sequence))
	for _, row := range input.sequence {
		body := row.body.traverse(steps)
		if row.required && len(body.values) == 0 {
			return alternativeResults{}
		}

		result.sequence = append(result.sequence, collectionRow{body: body, required: row.required, unordered: row.unordered})
		result.guaranteed = result.guaranteed && body.guaranteed
	}

	return result
}

// Flatten nested sequences in order. An optional enclosing group cannot
// contribute a required leaf. An object is itself a leaf even when its
// attributes contain collections.
func (input alternativeResults) flattened() alternativeResults {
	rows := input.sequenceRows()
	if rows == nil {
		if len(input.values) == 0 {
			return input
		}

		return applyCollection(stdlib.FlattenFunc, []cty.Value{input.value()}, input.guaranteed)
	}

	flattened := rows.flattenInto(orderedRows{}, collectionRow{required: true})
	if flattened == nil {
		return singleResult(cty.DynamicVal, false)
	}

	return flattened.tupleResult(input.guaranteed)
}

func (rows orderedRows) flattenInto(result orderedRows, parent collectionRow) orderedRows {
	for _, row := range rows {
		row.required = row.required && parent.required

		row.unordered = row.unordered || parent.unordered
		if nested := row.body.sequenceRows(); nested != nil {
			result = nested.flattenInto(result, row)
		} else {
			result = row.appendFlattenedValue(result)
		}

		if result == nil {
			return nil
		}
	}

	return result
}

func (row collectionRow) appendFlattenedValue(result orderedRows) orderedRows {
	if len(row.body.values) == 0 {
		return result // this optional row cannot evaluate successfully
	}

	if len(row.body.values) > 1 {
		return row.appendFlattenedChoices(result)
	}

	value := row.body.value()

	typ := value.Type()
	if typ == cty.DynamicPseudoType {
		return nil // this item could itself be a sequence
	}

	if !typ.IsListType() && !typ.IsTupleType() && !typ.IsSetType() {
		return append(result, row)
	}

	if value.IsMarked() {
		return nil // flatten propagates a nested sequence's marks to its result
	}

	if value.IsNull() {
		return append(result, row)
	}

	if !knownCollection(value) {
		return nil
	}

	row.unordered = row.unordered || partialSet(value)
	for _, elem := range value.Elements() {
		child := row
		child.body = singleResult(elem, row.body.guaranteed)

		result = child.appendFlattenedValue(result)
		if result == nil {
			return nil
		}
	}

	return result
}

// Flatten each successful value before aligning its leaves by position. A
// fallback may supply a tuple where another arm supplies an object directly.
func (row collectionRow) appendFlattenedChoices(result orderedRows) orderedRows {
	choices := alternativeResults{guaranteed: row.body.guaranteed}
	for _, possible := range row.body.values {
		wrapped := cty.TupleVal([]cty.Value{possible})

		flattened, err := stdlib.FlattenFunc.Call([]cty.Value{wrapped})
		if err != nil || !knownCollection(flattened) {
			return nil
		}

		choices.values = append(choices.values, flattened)
		// A nested partial set can reorder the flattened positions.
		row.unordered = row.unordered || !possible.IsWhollyKnown()
	}

	for _, child := range (orderedRows{}).appendInput(choices) {
		child.required = child.required && row.required
		child.unordered = child.unordered || row.unordered
		result = append(result, child)
	}

	return result
}

type iterationOperand func(hclsyntax.Expression, map[string]cty.Value) alternativeResults

// A tuple or object placeholder can omit the alternatives for a nested
// child. A traversal of the iterator can select those alternatives directly.
func (operand iterationOperand) withChildren(variable string, body alternativeResults) iterationOperand {
	if len(body.values) != 1 || !body.hasChoices() {
		return operand
	}

	return func(part hclsyntax.Expression, bindings map[string]cty.Value) alternativeResults {
		ref, diags := hcl.AbsTraversalForExpr(part)
		if !diags.HasErrors() && ref.RootName() == variable {
			return body.traverse(ref[1:])
		}

		return operand(part, bindings)
	}
}

func (operand iterationOperand) filter(loop *hclsyntax.ForExpr, bindings map[string]cty.Value) (cty.Value, bool) {
	if loop.CondExpr == nil {
		return cty.True, true
	}

	return operand(loop.CondExpr, bindings).guard()
}

// A filter can select exactly one row even when its input length varies.
// Once an input position can shift, only the value binding remains reliable.
func projectTupleRows(loop *hclsyntax.ForExpr, input alternativeResults, operand iterationOperand, observed map[int]cty.Value) alternativeResults {
	result := singleResult(cty.DynamicVal, input.guaranteed)
	result.sequence = orderedRows{}
	fixed := true

	for i, row := range input.sequence {
		key := cty.UnknownVal(cty.Number).RefineNotNull()
		if input.value().Type().IsSetType() {
			key = row.body.value()
		} else if fixed && !row.unordered {
			key = cty.NumberIntVal(int64(i))
		}

		fixed = fixed && row.required && !row.unordered

		if value, found := observed[i]; found {
			result.sequence = append(result.sequence, collectionRow{required: true, body: singleResult(value, true)})

			continue
		}

		projected, ok := projectTupleRow(loop, key, row, operand)
		if !ok {
			return singleResult(cty.DynamicVal, false)
		}

		if projected.required && len(projected.body.values) == 0 {
			return alternativeResults{}
		}

		result.guaranteed = result.guaranteed && projected.body.guaranteed
		if len(projected.body.values) > 0 {
			result.sequence = append(result.sequence, projected)
		}
	}

	return result.sequence.tupleResult(result.guaranteed)
}

func projectTupleRow(loop *hclsyntax.ForExpr, key cty.Value, row collectionRow, operand iterationOperand) (collectionRow, bool) {
	projected := collectionRow{required: row.required, unordered: row.unordered}
	// The input already accounts for constructing all rows. The filter and
	// body run only for alternatives in which this row exists.
	projected.body.guaranteed = true
	operand = operand.withChildren(loop.ValVar, row.body)

	for _, value := range row.body.values {
		vars := iterationVariables(loop, key, value)

		keep, guardGuaranteed := operand.filter(loop, vars)
		if keep == cty.NilVal {
			return collectionRow{}, false
		}

		projected.body.guaranteed = projected.body.guaranteed && guardGuaranteed

		projected.required = projected.required && keep.IsKnown() && keep.True()
		if keep.IsKnown() && keep.False() {
			continue
		}

		body := operand(loop.ValExpr, vars)

		guaranteed := projected.body.guaranteed && body.guaranteed
		if len(row.body.values) == 1 {
			projected.body = body
		} else {
			projected.body.values = append(projected.body.values, body.values...)
		}

		projected.body.guaranteed = guaranteed
	}

	return projected, true
}

// A key can select a row only when all of that row's alternatives agree on
// its name and pass the filter. Distinct rows can share a name when grouped.
func projectKeyedRows(loop *hclsyntax.ForExpr, rows orderedRows, guaranteed bool, operand iterationOperand, observed map[int]cty.Value) alternativeResults {
	members := map[string]orderedRows{}
	fixed := true

	for i, row := range rows {
		key := cty.UnknownVal(cty.Number).RefineNotNull()
		if fixed && !row.unordered {
			key = cty.NumberIntVal(int64(i))
		}

		fixed = fixed && row.required && !row.unordered

		choices, certain := keyedAlternatives(loop, key, row, operand, observed[i])
		if choices == nil {
			return singleResult(cty.DynamicVal, false)
		}

		guaranteed = guaranteed && certain

		for name, member := range choices {
			if _, duplicate := members[name]; duplicate && !loop.Group {
				return singleResult(cty.DynamicVal, false)
			}

			members[name] = append(members[name], member)
		}
	}

	return groupedRows(members, loop.Group, guaranteed)
}

func keyedAlternatives(loop *hclsyntax.ForExpr, key cty.Value, row collectionRow, operand iterationOperand, observed cty.Value) (map[string]collectionRow, bool) {
	operand = operand.withChildren(loop.ValVar, row.body)
	result := map[string]collectionRow{}

	if observed != cty.NilVal {
		name, known := operand(loop.KeyExpr, iterationVariables(loop, key, row.body.value())).keyName()
		if known {
			result[name] = collectionRow{required: true, body: singleResult(observed, true)}

			return result, true
		}
	}

	required := row.required
	guaranteed := true

	for _, value := range row.body.values {
		vars := iterationVariables(loop, key, value)

		keep, valid := operand.filter(loop, vars)
		if keep == cty.NilVal {
			return nil, false
		}

		guaranteed = guaranteed && valid
		required = required && keep.IsKnown() && keep.True()

		if keep.IsKnown() && keep.False() {
			continue
		}

		name, known := operand(loop.KeyExpr, vars).keyName()
		if !known {
			return nil, false
		}

		body := operand(loop.ValExpr, vars)
		if len(body.values) == 0 {
			return nil, false
		}

		guaranteed = guaranteed && body.guaranteed

		member := result[name]
		if len(member.body.values) == 0 {
			member.body = body
		} else {
			member.body = alternativeResults{values: append(member.body.values, body.values...), guaranteed: member.body.guaranteed && body.guaranteed}
		}

		member.unordered = row.unordered
		result[name] = member
	}

	for name, member := range result {
		member.required = required && len(result) == 1
		result[name] = member
	}

	return result, guaranteed
}
