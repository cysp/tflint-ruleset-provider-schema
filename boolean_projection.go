package main

import (
	"maps"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/tryfunc"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

// Filtering rows independently loses correlations, e.g. when one row is
// guarded by p and another by !p. HCL can evaluate the complete projection
// for each value of a single public Boolean. Keep the complete successful
// results and account for failures that an enclosing operation can catch.
func (reader expressionReader) booleanProjections(loop *hclsyntax.ForExpr) (alternativeResults, bool) {
	if loop.CondExpr == nil {
		return alternativeResults{}, false
	}

	result, ok := reader.booleanOutcomes(loop)

	return result, ok && (len(result.values) == 1 || loop.KeyExpr == nil)
}

// Each trial uses complete public bindings. Lazy calls therefore see actual
// failures, and repeated reads of a module variable see the same value.
func (reader expressionReader) booleanOutcomes(expr hcl.Expression) (alternativeResults, bool) {
	trial := booleanProjection{}

	return trial.outcomes(reader, expr)
}

func (trial *booleanProjection) outcomes(reader expressionReader, expr hcl.Expression) (alternativeResults, bool) {
	inputs := []cty.Value{cty.False, cty.True, cty.NullVal(cty.Bool)}
	result := alternativeResults{guaranteed: true}

	for _, input := range inputs {
		if input.IsNull() && !trial.nullable {
			break
		}

		trial.binding = input
		trial.failedLocal = false
		trial.locals = map[string]cty.Value{}

		value, supported := trial.evaluate(reader, expr)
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

	if len(result.values) == 0 {
		return alternativeResults{}, false
	}

	return result, true
}

// The lazy functions belong only in the concrete trials. A host can fold
// their arguments differently when a condition has not yet been bound.
var projectionFunctions = func() map[string]function.Function { //nolint:gochecknoglobals // immutable evaluator declarations
	functions := maps.Clone(iteratorFunctions)
	for name, impl := range map[string]function.Function{
		"can": tryfunc.CanFunc, "try": tryfunc.TryFunc,
		"merge": stdlib.MergeFunc, "jsonencode": stdlib.JSONEncodeFunc, "jsondecode": stdlib.JSONDecodeFunc,
	} {
		functions[name] = impl
		functions["core::"+name] = impl
	}

	return functions
}()

type booleanProjection struct {
	requireReadableInput bool
	nullable             bool
	failedLocal          bool
	name                 string
	binding              cty.Value
	locals               map[string]cty.Value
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
	functions := map[string]function.Function{}
	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		if call, ok := child.(*hclsyntax.FunctionCallExpr); ok {
			operation, known := projectionFunctions[call.Name]
			if !known {
				supported = false
			} else if _, seen := functions[call.Name]; !seen {
				functions[call.Name] = concreteFunction(operation, &supported)
			}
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

	ctx.Functions = functions

	value, diags := expr.Value(ctx)

	if !supported {
		return cty.NilVal, false
	}

	if diags.HasErrors() {
		return cty.NilVal, true
	}

	return value, true
}

// A trial has concrete inputs. An unknown result from a local function is
// missing evidence, even when a surrounding call can hide the value or catch
// an error. Preserve that distinction through HCL's lazy evaluation.
func concreteFunction(operation function.Function, supported *bool) function.Function {
	return function.New(&function.Spec{
		Params: operation.Params(), VarParam: operation.VarParam(), Type: operation.ReturnTypeForValues,
		Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
			value, err := operation.Call(args)
			if err == nil && !value.IsWhollyKnown() {
				*supported = false
			}

			return value, err //nolint:wrapcheck // Preserve cty argument errors for HCL's call diagnostics.
		},
	})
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
		return trial.input(reader, expr, ref, attr.Name)
	}

	return cty.NilVal, false
}

// A concrete witness needs a readable input. Other projections keep all
// possibilities when the host cannot read an authored reference.
func (trial *booleanProjection) input(reader expressionReader, expr hcl.Expression, ref hcl.Traversal, name string) (cty.Value, bool) {
	decl := reader.variableDeclaration(ref)
	if decl == cty.NilVal || decl.ContainsMarked() {
		return cty.NilVal, false
	}

	value, known := reader.value(expr)
	if !known && trial.requireReadableInput || known && value.ContainsMarked() {
		return cty.NilVal, false
	}

	if known && value.IsWhollyKnown() {
		return value, true
	}

	if decl.Type() == cty.Bool && (trial.name == "" || trial.name == name) {
		trial.name = name
		trial.nullable = !decl.Range().DefinitelyNotNull() && (!trial.requireReadableInput || !value.Range().DefinitelyNotNull())

		return trial.binding, true
	}

	return cty.NilVal, false
}
