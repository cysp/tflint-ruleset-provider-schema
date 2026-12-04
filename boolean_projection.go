package main

import (
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/set"
)

// Filtering rows independently loses correlations, e.g. when one row is
// guarded by p and another by !p. HCL can evaluate the complete projection
// for each value of a single public Boolean. Keep the complete successful
// results and account for failures that an enclosing operation can catch.
func (reader expressionReader) booleanProjections(loop *hclsyntax.ForExpr) (alternativeResults, bool) {
	if loop.CondExpr == nil {
		return alternativeResults{}, false
	}

	trial := booleanProjection{}
	inputs := []cty.Value{cty.False, cty.True, cty.NullVal(cty.Bool)}
	result := alternativeResults{guaranteed: true}

	for _, input := range inputs {
		if input.IsNull() && !trial.nullable {
			break
		}

		trial.binding = input
		trial.failedLocal = false
		trial.locals = map[string]cty.Value{}

		value, supported := trial.evaluate(reader, loop)
		if !supported || trial.name == "" {
			return alternativeResults{}, false
		}

		if value == cty.NilVal || trial.failedLocal {
			result.guaranteed = false

			continue
		}

		if !value.IsWhollyKnown() || value.ContainsMarked() {
			return alternativeResults{}, false
		}

		if !slices.ContainsFunc(result.values, value.RawEquals) {
			result.values = append(result.values, value)
		}
	}

	if len(result.values) == 0 || len(result.values) > 1 && loop.KeyExpr != nil {
		return alternativeResults{}, false
	}

	return result, true
}

type booleanProjection struct {
	nullable    bool
	failedLocal bool
	name        string
	binding     cty.Value
	locals      map[string]cty.Value
}

// An unavailable function or external reference is missing evidence, not an
// evaluation failure. Check the context even for an unselected conditional
// arm: its type participates in HCL's result coercion.
func (trial *booleanProjection) evaluate(reader expressionReader, expr hcl.Expression) (cty.Value, bool) {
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

	scope := evaluationScope{module: func(ref hcl.Expression) (cty.Value, bool) {
		return trial.reference(reader, ref)
	}}

	ctx := scope.evaluationContext(expr)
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

func (trial *booleanProjection) reference(reader expressionReader, expr hcl.Expression) (cty.Value, bool) {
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

		local := reader.locals[attr.Name]
		if local != nil {
			trial.locals[attr.Name] = cty.NilVal // break cycles

			value, supported := trial.evaluate(reader.inModule(), local.Expr)
			if supported && value == cty.NilVal {
				// A failed module local is a dependency error even in an unselected arm.
				trial.failedLocal = true
				value = cty.DynamicVal
			}

			trial.locals[attr.Name] = value

			return value, supported && value != cty.NilVal
		}
	case "var":
		decl := reader.variableDeclaration(ref)
		if decl == cty.NilVal || decl.ContainsMarked() {
			return cty.NilVal, false
		}

		value, known := reader.value(expr)
		if known && value.ContainsMarked() {
			return cty.NilVal, false
		}

		if known && value.IsWhollyKnown() {
			return value, true
		}

		if decl.Type() == cty.Bool && (trial.name == "" || trial.name == attr.Name) {
			trial.name = attr.Name
			trial.nullable = !decl.Range().DefinitelyNotNull()

			return trial.binding, true
		}
	}

	return cty.NilVal, false
}

// Compare the original typed rows without the element coercion a Terraform
// set would perform. A duplicate at this common source needs only one visit.
type projectionRowEquality struct{}

func (projectionRowEquality) Hash(row cty.Value) int                { return row.Hash() }
func (projectionRowEquality) Equivalent(left, right cty.Value) bool { return left.RawEquals(right) }
func (projectionRowEquality) SameRules(other set.Rules[cty.Value]) bool {
	_, same := other.(projectionRowEquality)

	return same
}

// Retain independently located rows. A row present in every successful tuple
// can also be visited by a list or set conversion, without giving it a
// position or changing the length used by an index or tuple conversion.
func (results alternativeResults) addCommonRows(reader expressionReader, rows *shape, span hcl.Range) {
	equality := projectionRowEquality{}

	shared := set.NewSetFromSlice(equality, results.values[0].AsValueSlice())
	for _, value := range results.values[1:] {
		shared = shared.Intersection(set.NewSetFromSlice(equality, value.AsValueSlice()))
	}

	for row := range rows.allElements {
		known, ok := row.value(reader)
		if !ok || !known.IsWhollyKnown() || known.ContainsMarked() {
			return // this authored row might already own the finding
		}

		shared.Remove(known)
	}

	for _, value := range shared.Values() {
		rows.unindexedElements = append(rows.unindexedElements, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(value, span)}})
	}
}
