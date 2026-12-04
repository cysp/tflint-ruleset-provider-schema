package main

import (
	"maps"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// Let HCL apply its own filter, key conversion, ordering and grouping to the
// iterator bindings. The provider-facing body can then use the ordinary shape
// reader in the scope of each surviving iteration.
func (reader expressionReader) comprehension(expr *hclsyntax.ForExpr, host cty.Value) shape {
	if host == cty.NilVal {
		if value, ok := reader.value(expr); ok {
			host = value
		}
	}

	input := reader.iterationInput(expr.CollExpr)
	// A folded iterator binding may represent only the first successful try
	// arm. Project the retained alternatives before accepting a host binding.
	if projected, ok := reader.recoveredProjection(expr, input); ok {
		return projected
	}

	if partialSet(input) && (expr.KeyExpr == nil || expr.Group) {
		evidence := reader.forAlternatives(expr)
		if expr.Group {
			return evidence.memberShape(expr.Range())
		}

		result := evidence.sequence.shape(expr.Range())
		result.restricted = true

		return result
	}

	layout := reader.projectIterations(expr, input)

	projected := knownCollection(layout)
	if !projected {
		// A Terraform function of the iterator may be evaluable only by the
		// host. Its result proves membership if the collection, filter and
		// keys are public. It does not identify the surviving input iterators.
		projection := *expr
		projection.ValExpr = &hclsyntax.LiteralValueExpr{Val: cty.DynamicVal}

		marked, unavailable := reader.inputProtection(&projection)
		if !knownCollection(host) || marked || unavailable || reader.protectedLookup(&projection) {
			return reader.requiredIterations(expr, input)
		}

		layout = host
	}

	if !knownCollection(host) || reader.protectedLookup(expr) {
		host = cty.NilVal
	}

	makeElement := func(token, value cty.Value) sourceExpr {
		bindings := map[string]cty.Value{expr.ValVar: cty.DynamicVal}
		if expr.KeyVar != "" {
			bindings[expr.KeyVar] = cty.DynamicVal
		}

		if projected {
			bindings = token.AsValueMap()
		}

		scope := reader.inIteration(expr, bindings)

		return sourceExpr{expr: expr.ValExpr, bound: value, scope: &scope}
	}

	result := collectionShape(layout, expr.Range(), func(key, member cty.Value) sourceExpr {
		value := collectionValue(host, key)
		if !expr.Group {
			return makeElement(member, value)
		}

		group := collectionShape(member, expr.Range(), func(index, token cty.Value) sourceExpr {
			return makeElement(token, collectionValue(value, index))
		})

		return sourceExpr{expr: &generatedGroup{hcl.StaticExpr(cty.DynamicVal, expr.Range()), group}}
	})
	result.restricted = true // each body owns its own evidence and binding

	return result
}

// A single unresolved filter makes HCL's whole tuple unknown. Publicly true
// iterations still produce elements, even after an uncertain position.
func (reader expressionReader) requiredIterations(loop *hclsyntax.ForExpr, input cty.Value) shape {
	alternatives, ok := reader.booleanProjections(loop)
	if ok && len(alternatives.values) == 1 {
		return alternatives.shape(reader, loop.Range())
	}

	result := reader.independentIterations(loop, input)
	if ok {
		alternatives.addCommonRows(reader, &result, loop.Range())
	}

	return result
}

func (reader expressionReader) independentIterations(loop *hclsyntax.ForExpr, input cty.Value) shape {
	result := shape{restricted: true}

	if loop.Group {
		return reader.forAlternatives(loop).memberShape(loop.Range())
	}

	if loop.KeyExpr != nil || !knownCollection(input) {
		if loop.KeyExpr == nil {
			rows := reader.forAlternatives(loop).sequence
			if rows != nil {
				return rows.shape(loop.Range())
			}
		}

		return result
	}

	if loop.CondExpr == nil {
		return result
	}

	result.elements = []sourceExpr{}

	for key, value := range input.Elements() {
		scope := reader.iterationScope(loop, key, value)
		keep, known := scope.publicBool(loop.CondExpr)

		if !known {
			result.partialElements = true
		} else if keep {
			appendElement(&result, sourceExpr{expr: loop.ValExpr, scope: &scope})
		}
	}

	return result
}

func (reader expressionReader) recoveredProjection(loop *hclsyntax.ForExpr, source cty.Value) (shape, bool) {
	if !knownCollection(source) || !reader.unresolvedInputs(loop.CollExpr, map[string]bool{}) {
		return shape{}, false
	}

	input := reader.alternative(loop.CollExpr)
	rows := input.sequenceRows()

	if !slices.ContainsFunc(rows, func(row collectionRow) bool { return !row.required || row.body.hasChoices() }) {
		return shape{}, false
	}

	result := reader.projectAlternatives(loop, input)
	if loop.KeyExpr != nil {
		return result.memberShape(loop.Range()), true
	}

	projected := result.sequence.shape(loop.Range())
	projected.restricted = true

	return projected, true
}

type generatedGroup struct {
	hcl.Expression

	shape shape
}

func knownCollection(value cty.Value) bool {
	return value != cty.NilVal && value.IsKnown() && !value.IsNull() && !value.IsMarked() && value.CanIterateElements()
}

func collectionValue(value, key cty.Value) cty.Value {
	if value == cty.NilVal {
		return cty.NilVal
	}

	child, diags := hcl.Index(value, key, nil)
	if diags.HasErrors() {
		return cty.NilVal
	}

	return child
}

// Recover authored positions and public fields when a sibling is protected
// or deferred until apply. A splat can also iterate a single non-null object.
func (reader expressionReader) iterationInput(expr hcl.Expression) cty.Value {
	if input, ok := reader.value(expr); ok && input.IsKnown() && !input.IsMarked() && !reader.protectedLookup(expr) {
		return input
	}

	return reader.alternativeValue(expr)
}

func (reader expressionReader) projectIterations(expr *hclsyntax.ForExpr, input cty.Value) cty.Value {
	control := func(part hclsyntax.Expression, bindings map[string]cty.Value) cty.Value {
		value, ok := reader.inIteration(expr, bindings).selectorValue(part)
		if !ok {
			return cty.DynamicVal
		}

		return value
	}

	return evaluateIterations(expr, input, control, func(_ hclsyntax.Expression, bindings map[string]cty.Value) cty.Value {
		return cty.ObjectVal(bindings)
	})
}

// Rebuild the collection before selecting a try arm. HCL decides which
// iterations survive, how keys convert to strings, and how groups are formed.
func (reader expressionReader) forAlternatives(loop *hclsyntax.ForExpr) alternativeResults {
	result := reader.projectAlternatives(loop, reader.alternative(loop.CollExpr))
	// A known outer tuple can still contain a filtered tuple whose rows
	// depend on the outer binding. Evaluate the enclosing lexical scope.
	if len(result.values) != 0 && !result.value().IsWhollyKnown() {
		if alternatives, ok := reader.booleanProjections(loop); ok {
			if len(alternatives.values) == 1 {
				return alternatives
			}
			// Keep the authored rows and their positions for collection operations.
			result.values = alternatives.values
			result.guaranteed = alternatives.guaranteed
		}
	}

	return result
}

func (reader expressionReader) projectAlternatives(loop *hclsyntax.ForExpr, input alternativeResults) alternativeResults {
	if len(input.values) == 0 {
		return input
	}

	operand := func(part hclsyntax.Expression, bindings map[string]cty.Value) alternativeResults {
		ref, diags := hcl.AbsTraversalForExpr(part)
		if !diags.HasErrors() {
			if value, bound := bindings[ref.RootName()]; bound {
				return singleResult(value, true).traverse(ref[1:])
			}
		}

		return reader.inIteration(loop, bindings).alternative(part)
	}

	if input.stringSet != nil && input.value().Type().IsSetType() {
		input.sequence = input.stringSet.rows(false)
	}

	if rows := input.sequenceRows(); rows != nil {
		var fixed map[int]cty.Value

		recovered := slices.ContainsFunc(rows, func(row collectionRow) bool { return row.body.hasChoices() })
		if recovered {
			fixed = reader.stableHostRows(loop, rows)
		}

		if loop.KeyExpr == nil {
			input.sequence = rows

			return projectTupleRows(loop, input, operand, fixed)
		}

		if recovered {
			return projectKeyedRows(loop, rows, input.guaranteed, operand, fixed)
		}
	}

	if partialSet(input.value()) {
		return possibleFilteredElements(loop, input, operand)
	}

	control := func(part hclsyntax.Expression, bindings map[string]cty.Value) cty.Value {
		result := operand(part, bindings)
		if !result.guaranteed || result.value().IsMarked() {
			return cty.DynamicVal
		}

		return result.value()
	}

	guaranteed := input.guaranteed
	value := evaluateIterations(loop, input.value(), control, func(part hclsyntax.Expression, bindings map[string]cty.Value) cty.Value {
		result := operand(part, bindings)
		guaranteed = guaranteed && result.guaranteed

		return result.value()
	})

	if !knownCollection(value) {
		return possibleFilteredElements(loop, input, operand)
	}

	return singleResult(value, guaranteed)
}

// A protected predicate may omit a row. Check its body whenever the
// predicate can be true, without choosing a length or an index.
func possibleFilteredElements(loop *hclsyntax.ForExpr, input alternativeResults, operand iterationOperand) alternativeResults {
	result := singleResult(cty.DynamicVal, false)
	if !knownCollection(input.value()) {
		return result
	}

	rows := orderedRows{}

	unordered := partialSet(input.value()) && (loop.KeyExpr == nil || loop.Group)
	members := map[string]orderedRows{}
	guaranteed := input.guaranteed

	for key, value := range input.value().Elements() {
		vars := iterationVariables(loop, key, value)

		keep, guardGuaranteed := operand.filter(loop, vars)
		if keep == cty.NilVal {
			return result
		}

		guaranteed = guaranteed && guardGuaranteed

		if keep.IsKnown() && keep.False() {
			continue
		}

		body := operand(loop.ValExpr, vars)
		if keep.IsKnown() && len(body.values) == 0 {
			return alternativeResults{}
		}

		row := collectionRow{body: body, required: keep.IsKnown(), unordered: unordered}
		guaranteed = guaranteed && body.guaranteed

		if loop.KeyExpr == nil {
			rows = append(rows, row)

			continue
		}

		// Even an optional iteration can invalidate the entire object with
		// a null or duplicate key. Unknown and protected names cannot order it.
		name, known := operand(loop.KeyExpr, vars).keyName()
		if _, duplicate := members[name]; !known || duplicate && !loop.Group {
			return result
		}

		members[name] = append(members[name], row)
	}

	result.guaranteed = guaranteed
	if loop.KeyExpr == nil {
		result.sequence = rows

		return result
	}

	return groupedRows(members, loop.Group, guaranteed)
}

func groupedRows(members map[string]orderedRows, grouped, guaranteed bool) alternativeResults {
	result := singleResult(cty.DynamicVal, guaranteed)
	// Group members retain input order; Terraform orders the outer names.
	result.objectRows = orderedRows{}
	result.children = make(map[string]alternativeResults, len(members))

	for _, name := range slices.Sorted(maps.Keys(members)) {
		group := members[name]

		row := group[0]
		if grouped {
			row = group.asGroup(guaranteed)
		}

		if row.required {
			result.children[name] = row.body
		}

		result.objectRows = append(result.objectRows, row)
	}

	return result
}

func (rows orderedRows) asGroup(guaranteed bool) collectionRow {
	if len(rows) == 1 {
		rows[0].unordered = false
	}

	body := singleResult(cty.DynamicVal, guaranteed)
	body.sequence = rows

	return collectionRow{body: body, required: slices.ContainsFunc(rows, func(row collectionRow) bool { return row.required })}
}

// Only names containing a required row can be selected unconditionally.
func (groups alternativeResults) memberShape(span hcl.Range) shape {
	result := shape{restricted: true, present: map[string]bool{}}

	for name, group := range groups.children {
		result.present[name] = true
		result.items = append(result.items, objectItem{name: name, literal: true, keyRange: span, value: group.source(span)})
	}

	return result
}

type iterationEvaluator func(hclsyntax.Expression, map[string]cty.Value) cty.Value

type iterationExpression struct {
	hclsyntax.Expression

	evaluate iterationEvaluator
}

func (expr *iterationExpression) Value(ctx *hcl.EvalContext) (cty.Value, hcl.Diagnostics) {
	return expr.evaluate(expr.Expression, ctx.Variables), nil
}

func evaluateIterations(expr *hclsyntax.ForExpr, input cty.Value, control, body iterationEvaluator) cty.Value {
	if !knownCollection(input) {
		return cty.NilVal
	}

	projected := *expr
	projected.CollExpr = &hclsyntax.LiteralValueExpr{Val: input}
	projected.ValExpr = &iterationExpression{expr.ValExpr, body}

	if expr.CondExpr != nil {
		projected.CondExpr = &iterationExpression{expr.CondExpr, control}
	}

	if expr.KeyExpr != nil {
		projected.KeyExpr = &iterationExpression{expr.KeyExpr, control}
	}

	value, diags := projected.Value(&hcl.EvalContext{})
	if diags.HasErrors() {
		return cty.NilVal
	}

	return value
}

func (reader expressionReader) iterationScope(loop *hclsyntax.ForExpr, key, value cty.Value) expressionReader {
	return reader.inIteration(loop, iterationVariables(loop, key, value))
}

func iterationVariables(loop *hclsyntax.ForExpr, key, value cty.Value) map[string]cty.Value {
	bindings := map[string]cty.Value{loop.ValVar: value}
	if loop.KeyVar != "" {
		bindings[loop.KeyVar] = key
	}

	return bindings
}

func (reader expressionReader) inIteration(loop *hclsyntax.ForExpr, variables map[string]cty.Value) expressionReader {
	parent := reader
	scope := evaluationScope{requireValueEvidence: reader.requireValueEvidence, module: parent.value, iterators: variables}

	reader.eval = func(expr hcl.Expression) (cty.Value, bool) {
		if !loop.Range().Overlaps(expr.Range()) {
			return parent.value(expr)
		}

		return scope.evaluate(expr)
	}
	reader = reader.shadowedBy(variables)

	return reader
}
