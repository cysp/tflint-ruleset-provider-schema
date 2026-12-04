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

		return sourceExpr{expr: &generatedGroup{hcl.StaticExpr(cty.DynamicVal, expr.Range()), group.elements}}
	})
	result.restricted = true // each body owns its own evidence and binding

	return result
}

// A single unresolved filter makes HCL's whole tuple unknown. Publicly true
// iterations still produce elements, even after an uncertain position.
func (reader expressionReader) requiredIterations(loop *hclsyntax.ForExpr, input cty.Value) shape {
	result := shape{restricted: true}
	if loop.KeyExpr != nil || loop.CondExpr == nil || !knownCollection(input) {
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

type generatedGroup struct {
	hcl.Expression

	elements []sourceExpr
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
	input := reader.alternative(loop.CollExpr)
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

// Rows are in tuple order or, for values(object), in output key order.
// Keep the predicate's evidence separate from the possible body values.
type filteredRow struct {
	body     alternativeResults
	required bool
}

type filteredRows []filteredRow

func (rows filteredRows) sequence() *sequenceAlternatives {
	sequence := &sequenceAlternatives{}
	for _, row := range rows {
		sequence.elements = append(sequence.elements, row.body.values...)

		sequence.partial = sequence.partial || !row.required
		if !sequence.partial {
			sequence.prefix = append(sequence.prefix, row.body)
		}
	}

	return sequence
}

func (rows filteredRows) shape(span hcl.Range) shape {
	if rows == nil {
		return shape{}
	}

	result := shape{elements: []sourceExpr{}, restricted: true}

	for _, row := range rows {
		if !row.required {
			result.partialElements = true

			continue
		}

		appendElement(&result, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(row.body.value(), span)}})
	}

	return result
}

// A protected predicate may omit a row. Check its body whenever the
// predicate can be true, without choosing a length or an index.
func possibleFilteredElements(loop *hclsyntax.ForExpr, input alternativeResults, operand func(hclsyntax.Expression, map[string]cty.Value) alternativeResults) alternativeResults {
	result := singleResult(cty.DynamicVal, false)
	if loop.Group || loop.CondExpr == nil || !knownCollection(input.value()) {
		return result
	}

	var rows filteredRows

	members := map[string]filteredRow{}
	guaranteed := input.guaranteed

	for key, value := range input.value().Elements() {
		vars := iterationVariables(loop, key, value)

		keep, valid := operand(loop.CondExpr, vars).boolean()
		if !valid {
			return result
		}

		if keep.IsKnown() && keep.False() {
			continue
		}

		body := operand(loop.ValExpr, vars)
		if keep.IsKnown() && len(body.values) == 0 {
			return alternativeResults{}
		}

		row := filteredRow{body, keep.IsKnown()}
		guaranteed = guaranteed && keep.Range().DefinitelyNotNull() && body.guaranteed

		if loop.KeyExpr == nil {
			rows = append(rows, row)

			continue
		}

		// Even an optional iteration can invalidate the entire object with
		// a null or duplicate key. Unknown and protected names cannot order it.
		name, known := operand(loop.KeyExpr, vars).keyName()
		if _, duplicate := members[name]; !known || duplicate {
			return result
		}

		members[name] = row
	}

	result.guaranteed = guaranteed
	if loop.KeyExpr == nil {
		result.sequence = rows.sequence()
	} else {
		for _, name := range slices.Sorted(maps.Keys(members)) {
			rows = append(rows, members[name])
		}

		result.filteredObject = rows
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
