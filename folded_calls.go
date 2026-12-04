package main

import (
	"iter"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
)

// HCL can fold an expression on success even when a nullable input can make
// it fail. If try recovers with another value, a host binding for a dependent
// expression may describe only the first arm.
func (reader expressionReader) foldedRecovery(expr hcl.Expression) bool {
	reader.checkingHost = true

	return reader.dependsOnRecovery(expr, map[string]bool{})
}

func (reader expressionReader) dependsOnRecovery(expr hcl.Expression, seen map[string]bool) bool {
	if hcljson.IsJSONExpression(expr) {
		return reader.anyJSONChild(expr, func(child hcl.Expression) bool { return reader.dependsOnRecovery(child, seen) })
	}

	node, ok := expr.(hclsyntax.Node)
	if !ok {
		return false
	}

	folded := false
	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		call, ok := child.(*hclsyntax.FunctionCallExpr)
		if !folded && ok && !call.ExpandFinal {
			folded = reader.foldedCatch(call)
		}

		return nil
	})

	if folded {
		return true
	}

	for _, ref := range expr.Variables() {
		if local := reader.unvisitedLocal(ref, seen); local != nil && reader.localRecovery(local, seen) {
			return true
		}
	}

	return false
}

func (reader expressionReader) foldedCatch(call *hclsyntax.FunctionCallExpr) bool {
	name := strings.TrimPrefix(call.Name, "core::")
	if name != "try" && name != "can" {
		return false
	}

	value, known := reader.hostValue(call)
	if !known || !value.IsKnown() || !reader.unresolvedInputs(call, map[string]bool{}) {
		return false
	}

	if name == "can" {
		return len(call.Args) == 1 && !reader.alternative(call.Args[0]).guaranteed
	}

	results, _ := reader.tryResults(call)

	return results.refinesFoldedValue(value)
}

type localRecovery struct {
	folded  bool
	results *alternativeResults
}

// Local definitions have module scope even when a resource instance or
// comprehension uses them. Cache only that scope.
func (reader expressionReader) localRecovery(local *hcl.Attribute, seen map[string]bool) bool {
	if reader.module == nil || reader.module.foldedLocals == nil {
		return reader.inModule().dependsOnRecovery(local.Expr, seen)
	}

	cached := reader.module.foldedLocals
	if local, ok := cached[local.Name]; ok {
		return local.folded
	}

	scope := reader.module.reader()
	scope.checkingHost = true
	cached[local.Name] = localRecovery{folded: true} // cyclic module input cannot certify a host value
	cached[local.Name] = localRecovery{folded: scope.dependsOnRecovery(local.Expr, map[string]bool{})}

	return cached[local.Name].folded
}

// Independent recoveries can grow exponentially. Beyond the bound, the
// caller keeps the function result opaque, including its success guarantee.
const maxReplayedCalls = 32

func combinations(operands [][]cty.Value) (iter.Seq[[]cty.Value], bool) {
	count := 1
	for _, choices := range operands {
		if len(choices) == 0 || count > maxReplayedCalls/len(choices) {
			return nil, false
		}

		count *= len(choices)
	}

	return func(yield func([]cty.Value) bool) {
		args := make([]cty.Value, len(operands))
		for index := range count {
			for i, choices := range operands {
				args[i] = choices[index%len(choices)]
				index /= len(choices)
			}

			if !yield(args) {
				return
			}
		}
	}, true
}

// HCL checks argument expansion, arity and parameter coercion before the
// original function runs. A failing invocation remains relevant to try/can.
func (reader expressionReader) replayFunction(call *hclsyntax.FunctionCallExpr, operation function.Function) alternativeResults {
	operands := make([][]cty.Value, len(call.Args))
	result := alternativeResults{guaranteed: true}

	for i, expr := range call.Args {
		arg := reader.alternative(expr)
		result.guaranteed = result.guaranteed && arg.guaranteed
		operands[i] = arg.completeValues()
	}

	calls, supported := combinations(operands)
	if !supported {
		return singleResult(cty.DynamicVal, false)
	}

	invoked := *call
	invoked.Args = make([]hclsyntax.Expression, len(call.Args))
	ctx := &hcl.EvalContext{Functions: map[string]function.Function{call.Name: operation}}

	for args := range calls {
		for i, arg := range args {
			invoked.Args[i] = &hclsyntax.LiteralValueExpr{Val: arg, SrcRange: call.Args[i].Range()}
		}

		value, diags := invoked.Value(ctx)
		if diags.HasErrors() {
			result.guaranteed = false

			continue
		}

		if !value.IsWhollyKnown() || value.ContainsMarked() {
			return singleResult(cty.DynamicVal, false)
		}

		if !slices.ContainsFunc(result.values, value.RawEquals) {
			result.values = append(result.values, value)
		}
	}

	return result
}

// Rebuild fixed tuple and object constructors from their children. Partial
// sequence membership, marks and unknown payloads do not supply exact values.
func (input alternativeResults) completeValues() []cty.Value {
	if input.sequence != nil || input.objectRows != nil || input.stringSet != nil {
		return nil
	}

	if len(input.children) == 0 {
		if slices.ContainsFunc(input.values, func(v cty.Value) bool { return !v.IsWhollyKnown() || v.ContainsMarked() }) {
			return nil
		}

		return input.values
	}

	parent := input.value()
	if !knownCollection(parent) || !parent.Type().IsTupleType() && !parent.Type().IsObjectType() {
		return nil
	}

	parts := make([][]cty.Value, 0, parent.LengthInt())

	names := make([]string, 0, parent.LengthInt())
	for key, value := range parent.Elements() {
		part := singleResult(value, true)
		if child, ok := input.selectedChild(hcl.TraverseIndex{Key: key}); ok {
			part = child
		}

		parts = append(parts, part.completeValues())
		if key.Type() == cty.String {
			names = append(names, key.AsString())
		}
	}

	choices, ok := combinations(parts)
	if !ok {
		return nil
	}

	var values []cty.Value

	for members := range choices {
		if parent.Type().IsTupleType() {
			values = append(values, cty.TupleVal(members))

			continue
		}

		attrs := make(map[string]cty.Value, len(names))
		for i, name := range names {
			attrs[name] = members[i]
		}

		values = append(values, cty.ObjectVal(attrs))
	}

	return values
}
