package main

import (
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/zclconf/go-cty/cty"
)

type evaluationEvidence uint8

const (
	possibleValue evaluationEvidence = iota
	unavailable
	evaluationError
)

// TFLint can lack a binding or a function even when Terraform can evaluate
// the expression. An opaque host error establishes neither a conversion input
// nor a reason for try to advance to its next argument.
func (reader expressionReader) evaluationEvidence(expr hcl.Expression) evaluationEvidence {
	value, ok := reader.value(expr)
	if ok && value.IsKnown() {
		return possibleValue
	}

	if hcljson.IsJSONExpression(expr) {
		template, decoded := reader.decodedTemplate(expr.Range())
		if decoded && template != nil {
			expr = template
		}
	}

	expr = unwrapValue(expr)

	native := reader.nativeEvaluation(expr, ok)
	if native != unavailable {
		return native
	}

	// HCL evaluates every constructor operand, including overwritten object
	// members. One failed operand prevents the whole value from existing.
	pairs, objDiags := hcl.ExprMap(expr)
	if !objDiags.HasErrors() {
		result := possibleValue
		for _, pair := range pairs {
			result = max(result, reader.evaluationEvidence(pair.Key), reader.evaluationEvidence(pair.Value))
			if result == evaluationError {
				break
			}
		}

		return result
	}

	elems, listDiags := hcl.ExprList(expr)
	if !listDiags.HasErrors() {
		result := possibleValue
		for _, elem := range elems {
			result = max(result, reader.evaluationEvidence(elem))
			if result == evaluationError {
				break
			}
		}

		return result
	}

	if call, isCall := expr.(*hclsyntax.FunctionCallExpr); isCall && strings.TrimPrefix(call.Name, "core::") == "convert" && len(call.Args) == 2 && !call.ExpandFinal {
		return reader.conversionEvidence(call)
	}

	// Unknown host values still supply evidence. The raw success or failure
	// of an operation on a protected input cannot decide whether to report.
	marked, _ := reader.inputProtection(expr)
	if ok || marked || reader.protectedLookup(expr) {
		return possibleValue
	}

	return reader.deferredEvidence(expr)
}

// A deferred local has no host result. Its authored operands can still
// establish a value without choosing an apply-time binding.
func (reader expressionReader) deferredEvidence(expr hcl.Expression) evaluationEvidence {
	if reader.module != nil && reader.module.deferred(expr) && reader.reconstructAlternative(expr).guaranteed {
		return possibleValue
	}

	return unavailable
}

// A failed traversal has no result to inspect. Replay it from the nearest
// available prefix. Only marks on the path can protect a membership decision.
// Callers separately trace any protected selection that supplied the prefix.
func (reader expressionReader) publicTraversalError(ref hcl.Traversal) bool {
	for end := len(ref) - 1; end > 0; end-- {
		prefix := ref[:end]

		value, ok := reader.value(&hclsyntax.ScopeTraversalExpr{Traversal: prefix, SrcRange: prefix.SourceRange()})
		if !ok {
			continue
		}

		_, evidence := traversePublic(value, ref[end:])

		return evidence == evaluationError
	}

	return false
}

// A step through an opaque value has neither a public result nor a proven error.
func traversePublic(value cty.Value, steps hcl.Traversal) (cty.Value, evaluationEvidence) {
	for _, step := range steps {
		if !value.IsKnown() || value.IsMarked() {
			return cty.DynamicVal, unavailable
		}

		var diags hcl.Diagnostics

		value, diags = step.TraversalStep(value)
		if diags.HasErrors() {
			return cty.DynamicVal, evaluationError
		}
	}

	return value, possibleValue
}

func (reader expressionReader) nativeEvaluation(expr hcl.Expression, hostBound bool) evaluationEvidence {
	// Marking a value succeeds exactly when its operand evaluates.
	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok && strings.TrimPrefix(call.Name, "core::") == "sensitive" && len(call.Args) == 1 && !call.ExpandFinal {
		return reader.evaluationEvidence(call.Args[0])
	}

	if !hostBound {
		switch part := expr.(type) {
		case *hclsyntax.ScopeTraversalExpr:
			if reader.publicTraversalError(part.Traversal) && !reader.protectedLookup(part) {
				return evaluationError
			}
		case *hclsyntax.RelativeTraversalExpr, *hclsyntax.IndexExpr:
			if len(reader.reconstructAlternative(expr).values) == 0 {
				return evaluationError
			}
		}
	}

	node, native := expr.(hclsyntax.Node)
	if !native || callsFunction(node) {
		return unavailable
	}

	scope := evaluationScope{module: reader.publicOperand}

	ctx := scope.evaluationContext(expr)
	if ctx == nil {
		return unavailable
	}

	_, diags := expr.Value(ctx)
	if diags.HasErrors() {
		return evaluationError
	}

	return possibleValue
}

func (reader expressionReader) conversionEvidence(call *hclsyntax.FunctionCallExpr) evaluationEvidence {
	source := call.Args[0]

	input := reader.evaluationEvidence(source)
	if input != possibleValue {
		return input
	}

	target := parseConstraint(call.Args[1])

	value, ok := reader.publicOperand(source)
	if !ok || target.typ == cty.NilType {
		return unavailable
	}

	_, valid := target.convert(value)
	if !valid {
		return evaluationError
	}

	return possibleValue
}

// The host may not implement Terraform's explicit convert function. A
// concrete public operand can use the same constraint and defaults as a
// declared conversion. Never project a private value to infer its shape.
func (reader expressionReader) conversionResult(call *hclsyntax.FunctionCallExpr) alternativeResults {
	input := reader.alternative(call.Args[0])
	if len(input.values) == 0 {
		return input
	}

	value := input.value()
	target := parseConstraint(call.Args[1])

	marked, unavailable := reader.inputProtection(call.Args[0])
	if target.typ == cty.NilType || !value.IsWhollyKnown() || value.ContainsMarked() || marked || unavailable || reader.protectedLookup(call.Args[0]) {
		return singleResult(cty.DynamicVal, false)
	}

	result, ok := target.convert(value)
	if !ok {
		return alternativeResults{}
	}

	return singleResult(result, input.guaranteed)
}

// HCL's local evaluator has no Terraform function table. Its missing-function
// diagnostic describes this evaluation context.
func callsFunction(node hclsyntax.Node) bool {
	var hasFunction bool

	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		if _, ok := child.(*hclsyntax.FunctionCallExpr); ok {
			hasFunction = true
		}

		return nil
	})

	return hasFunction
}

func (reader expressionReader) publicOperand(expr hcl.Expression) (cty.Value, bool) {
	value, ok := reader.value(expr)
	if !ok || value.ContainsMarked() || reader.protectedLookup(expr) {
		return cty.NilVal, false
	}

	return value, true
}
