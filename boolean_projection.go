package main

import (
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// Filtering rows independently loses correlations, e.g. when one row is
// guarded by p and another by !p. HCL can evaluate the complete projection
// for each value of a single public Boolean. Keep an exact result only when
// every successful binding agrees, and retain failure for a caught operand.
func (reader expressionReader) invariantProjection(loop *hclsyntax.ForExpr) (alternativeResults, bool) {
	if loop.CondExpr == nil {
		return alternativeResults{}, false
	}

	trial := booleanProjection{reader: reader}
	inputs := []cty.Value{cty.False, cty.True, cty.NullVal(cty.Bool)}
	result := cty.NilVal
	guaranteed := true

	for _, input := range inputs {
		if input.IsNull() && reader.variables[trial.name].Range().DefinitelyNotNull() {
			break
		}

		trial.binding = input
		trial.locals = map[string]cty.Value{}

		value, supported := trial.evaluate(loop)
		if !supported || trial.name == "" {
			return alternativeResults{}, false
		}

		if value == cty.NilVal {
			guaranteed = false

			continue
		}

		if !value.IsWhollyKnown() || value.ContainsMarked() || result != cty.NilVal && !result.RawEquals(value) {
			return alternativeResults{}, false
		}

		result = value
	}

	if result == cty.NilVal {
		return alternativeResults{}, false
	}

	return singleResult(result, guaranteed), true
}

type booleanProjection struct {
	reader  expressionReader
	name    string
	binding cty.Value
	locals  map[string]cty.Value
}

// An unavailable function or external reference is missing evidence, not an
// evaluation failure. Check the context even for an unselected conditional
// arm: its type participates in HCL's result coercion.
func (trial *booleanProjection) evaluate(expr hcl.Expression) (cty.Value, bool) {
	node, native := expr.(hclsyntax.Node)
	if !native {
		return cty.NilVal, false
	}

	supported := true
	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		if call, ok := child.(*hclsyntax.FunctionCallExpr); ok {
			_, known := iteratorFunctions[call.Name]
			supported = supported && known
		}

		return nil
	})

	ctx := (evaluationScope{module: trial.reference}).evaluationContext(expr)
	if !supported || ctx == nil {
		return cty.NilVal, false
	}

	ctx.Functions = iteratorFunctions

	value, diags := expr.Value(ctx)
	if diags.HasErrors() {
		return cty.NilVal, true
	}

	return value, true
}

func (trial *booleanProjection) reference(expr hcl.Expression) (cty.Value, bool) {
	ref, diags := hcl.AbsTraversalForExpr(expr)
	if diags.HasErrors() || len(ref) != 2 {
		return cty.NilVal, false
	}

	attr, ok := ref[1].(hcl.TraverseAttr)
	if !ok {
		return cty.NilVal, false
	}

	switch ref.RootName() {
	case "local":
		if value, seen := trial.locals[attr.Name]; seen {
			return value, value != cty.NilVal
		}

		local := trial.reader.locals[attr.Name]
		if local != nil {
			trial.locals[attr.Name] = cty.NilVal // break cycles
			value, supported := trial.evaluate(local.Expr)
			trial.locals[attr.Name] = value

			return value, supported && value != cty.NilVal
		}
	case "var":
		decl := trial.reader.variableDeclaration(ref)
		if decl == cty.NilVal || decl.ContainsMarked() {
			return cty.NilVal, false
		}

		value, known := trial.reader.value(expr)
		if known && value.ContainsMarked() {
			return cty.NilVal, false
		}

		if known && value.IsWhollyKnown() {
			return value, true
		}

		if decl.Type() == cty.Bool && (trial.name == "" || trial.name == attr.Name) {
			trial.name = attr.Name

			return trial.binding, true
		}
	}

	return cty.NilVal, false
}
