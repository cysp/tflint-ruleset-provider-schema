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

	native, ok := expr.(hclsyntax.Expression)
	if !ok {
		return false
	}

	// A catch inside a comprehension can reference an iterator whose
	// name also exists in module scope. Only the free inputs of the
	// enclosing expression can vary between its concrete evaluations.
	if !reader.usesRecovery(native, seen) || !reader.unresolvedInputs(expr, map[string]bool{}) {
		return false
	}

	// An opaque host function still operates on its supplied values. An
	// unselected sibling inside an argument need not change that argument.
	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok {
		if _, supported := projectionFunctions[call.Name]; !supported {
			return slices.ContainsFunc(call.Args, func(arg hclsyntax.Expression) bool { return reader.dependsOnRecovery(arg, map[string]bool{}) })
		}
	}

	results, supported := reader.booleanOutcomes(expr)
	if supported && results.guaranteed && len(results.values) == 1 {
		value, known := reader.hostValue(expr)

		return known && value.IsWhollyKnown() && !value.RawEquals(results.value())
	}

	return true
}

func (reader expressionReader) usesRecovery(expr hclsyntax.Expression, seen map[string]bool) bool {
	var loops []*hclsyntax.ForExpr

	folded := false
	_ = hclsyntax.VisitAll(expr, func(child hclsyntax.Node) hcl.Diagnostics {
		switch part := child.(type) {
		case *hclsyntax.ForExpr:
			// VisitAll enters in depth-first order. Keep only possible
			// ancestors so unrelated sibling loops do not accumulate.
			for len(loops) > 0 && !loops[len(loops)-1].Range().Overlaps(part.Range()) {
				loops = loops[:len(loops)-1]
			}

			loops = append(loops, part)
		case *hclsyntax.FunctionCallExpr:
			name := strings.TrimPrefix(part.Name, "core::")
			if !folded && !part.ExpandFinal && (name == "try" || name == "can") {
				folded = reader.iterationCatch(part, loops)
			}
		}

		return nil
	})

	if !folded {
		for _, ref := range expr.Variables() {
			name, local := reader.localAttribute(ref)
			if local != nil && !seen[name] && reader.localRecovery(name, local, seen) && !reader.fixedRecoveryChild(ref) {
				folded = true

				break
			}
		}
	}

	return folded
}

// A catch may use an iterator field even though an unrelated field in the
// same input is unknown. Only iteration bodies introduce their bindings.
func (reader expressionReader) iterationCatch(call *hclsyntax.FunctionCallExpr, loops []*hclsyntax.ForExpr) bool {
	var enclosing []*hclsyntax.ForExpr

	needed := 0
	refs := call.Variables()

	for _, loop := range loops {
		if !loop.Range().Overlaps(call.NameRange) || loop.CollExpr.Range().Overlaps(call.NameRange) {
			continue
		}

		// A literal false filter excludes both the key and the value before
		// either needs its iterator bindings, even inside a nested loop.
		if filter, ok := unwrapValue(loop.CondExpr).(*hclsyntax.LiteralValueExpr); ok && filter.Val.RawEquals(cty.False) {
			return false
		}

		enclosing = append(enclosing, loop)
		for _, ref := range refs {
			if ref.RootName() == loop.ValVar || ref.RootName() == loop.KeyVar {
				needed = len(enclosing)
			}
		}
	}

	return reader.scopedCatch(call, enclosing[:needed])
}

func (reader expressionReader) scopedCatch(call *hclsyntax.FunctionCallExpr, loops []*hclsyntax.ForExpr) bool {
	if len(loops) == 0 {
		return reader.foldedCatch(call)
	}

	loop := loops[0]
	input := reader.iterationInput(loop.CollExpr)

	if !knownCollection(input) || partialSet(input) {
		return true
	}

	for key, value := range input.Elements() {
		if reader.iterationScope(loop, key, value).scopedCatch(call, loops[1:]) {
			return true
		}
	}

	return false
}

// The full constructor must succeed. Its fixed child can retain one value
// while other children depend on unrelated or recovered inputs.
func (reader expressionReader) fixedRecoveryChild(ref hcl.Traversal) bool {
	if len(ref) <= bindingSteps {
		return false
	}

	source := &hclsyntax.ScopeTraversalExpr{Traversal: ref, SrcRange: ref.SourceRange()}
	reader.checkingHost = false
	selection := reader.referenceAlternatives(source)

	value := selection.value()
	if !selection.guaranteed || selection.hasChoices() || !value.IsWhollyKnown() || value.ContainsMarked() {
		return false
	}

	host, ok := reader.hostValue(source)

	return !ok || !host.IsWhollyKnown() || value.RawEquals(host)
}

func (reader expressionReader) foldedCatch(call *hclsyntax.FunctionCallExpr) bool {
	name := strings.TrimPrefix(call.Name, "core::")
	if name != "try" && name != "can" {
		return false
	}

	value, known := reader.hostValue(call)
	if !reader.unresolvedInputs(call, map[string]bool{}) {
		return false
	}

	if name == "can" {
		if len(call.Args) != 1 {
			return false
		}

		arg := reader.alternative(call.Args[0])

		return len(arg.values) > 0 && !arg.guaranteed
	}

	results, _ := reader.tryResults(call)

	if !known || !value.IsKnown() {
		return !results.guaranteed || results.hasChoices()
	}

	return results.refinesFoldedValue(value)
}

type localRecovery struct {
	folded  bool
	results *alternativeResults
}

// Local definitions have module scope even when a resource instance or
// comprehension uses them. Cache only that scope.
func (reader expressionReader) localRecovery(name string, local *hcl.Attribute, seen map[string]bool) bool {
	if reader.module == nil || reader.module.foldedLocals == nil {
		seen[name] = true
		defer delete(seen, name)

		return reader.inModule().dependsOnRecovery(local.Expr, seen)
	}

	cached := reader.module.foldedLocals
	if local, ok := cached[name]; ok {
		return local.folded
	}

	scope := reader.module.reader()
	scope.checkingHost = true
	cached[name] = localRecovery{folded: true} // cyclic module input cannot certify a host value
	cached[name] = localRecovery{folded: scope.dependsOnRecovery(local.Expr, map[string]bool{})}

	return cached[name].folded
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
		if len(arg.values) == 0 {
			return arg
		}

		result.guaranteed = result.guaranteed && arg.guaranteed
		operands[i] = arg.replayOperands()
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

		// A local function can withhold a nonportable result without a
		// diagnostic. Its unknown value cannot certify that the call succeeds.
		result.guaranteed = result.guaranteed && value.IsWhollyKnown()
		// cty can select a public child even when another child is unknown.
		// A partial operand cannot certify that every concrete invocation succeeds.
		for _, arg := range args {
			result.guaranteed = result.guaranteed && arg.IsWhollyKnown() && !arg.ContainsMarked()
		}

		if !slices.ContainsFunc(result.values, value.RawEquals) {
			result.values = append(result.values, value)
		}
	}

	return result
}

// Rebuild fixed constructor positions. cty can project a public member
// without requiring a value for an unrelated unknown or marked payload.
func (input alternativeResults) replayOperands() []cty.Value {
	if input.sequence != nil || input.objectRows != nil || input.stringSet != nil {
		return nil
	}

	if len(input.children) == 0 {
		values := make([]cty.Value, len(input.values))
		for i, v := range input.values {
			if !v.IsWhollyKnown() || v.ContainsMarked() {
				v, _ = cty.TransformWithTransformer(v, publicReplayOperand{})
			}

			values[i] = v
		}

		return values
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

		parts = append(parts, part.replayOperands())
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

// A host can expose the provisional order of a partially known set. A
// positional function must receive an unknown set instead. Replace marked
// subtrees before traversal so their payload cannot influence evaluation.
type publicReplayOperand struct{}

func (publicReplayOperand) Enter(_ cty.Path, v cty.Value) (cty.Value, error) {
	if v.IsMarked() {
		return opaqueValue(v).WithSameMarks(v), nil
	}

	if partialSet(v) {
		return cty.UnknownVal(v.Type()), nil
	}

	return v, nil
}
func (publicReplayOperand) Exit(_ cty.Path, v cty.Value) (cty.Value, error) { return v, nil }
