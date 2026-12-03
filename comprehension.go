package main

import (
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

	layout := reader.projectIterations(expr)

	projected := knownCollection(layout)
	if !projected {
		// A Terraform function of the iterator may be evaluable only by the
		// host. Its result proves membership if the collection, filter and
		// keys are public. It does not identify the surviving input iterators.
		projection := *expr
		projection.ValExpr = &hclsyntax.LiteralValueExpr{Val: cty.DynamicVal}

		marked, unavailable := reader.inputProtection(&projection)
		if !knownCollection(host) || marked || unavailable || reader.protectedLookup(&projection) {
			return shape{restricted: true}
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

type iterationBindings struct{ hclsyntax.Expression }

func (*iterationBindings) Value(ctx *hcl.EvalContext) (cty.Value, hcl.Diagnostics) {
	return cty.ObjectVal(ctx.Variables), nil
}

// Recover authored positions and public fields when a sibling is protected
// or deferred until apply. A splat can also iterate a single non-null object.
func (reader expressionReader) iterationInput(expr hcl.Expression) cty.Value {
	if input, ok := reader.value(expr); ok && input.IsKnown() && !input.IsMarked() && !reader.protectedLookup(expr) {
		return input
	}

	return reader.alternativeValue(expr)
}

func (reader expressionReader) projectIterations(expr *hclsyntax.ForExpr) cty.Value {
	input := reader.iterationInput(expr.CollExpr)
	if !knownCollection(input) {
		return cty.NilVal
	}

	projected := *expr

	projected.CollExpr = &hclsyntax.LiteralValueExpr{Val: input}

	projected.ValExpr = &iterationBindings{expr.ValExpr}
	if expr.CondExpr != nil {
		projected.CondExpr = &iterationControl{expr.CondExpr, reader, expr}
	}

	if expr.KeyExpr != nil {
		projected.KeyExpr = &iterationControl{expr.KeyExpr, reader, expr}
	}

	value, diags := projected.Value(&hcl.EvalContext{})
	if diags.HasErrors() {
		return cty.NilVal
	}

	return value
}

type iterationControl struct {
	hclsyntax.Expression

	reader expressionReader
	loop   *hclsyntax.ForExpr
}

func (control *iterationControl) Value(ctx *hcl.EvalContext) (cty.Value, hcl.Diagnostics) {
	scope := control.reader.inIteration(control.loop, ctx.Variables)

	value, ok := scope.selectorValue(control.Expression)
	if !ok {
		value = cty.DynamicVal
	}

	return value, nil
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
	if _, shadowed := variables["local"]; shadowed {
		reader.locals = nil
	}

	return reader
}
