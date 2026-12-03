package main

import (
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/zclconf/go-cty/cty"
)

// TFLint can return a fresh sample of uuid, timestamp or bcrypt on each
// EvaluateExpr and block expansion. Terraform defers these calls until apply.
// Rendered templates can call the same functions outside the visible AST.
// A sample from either source cannot establish which key or instance survives.
func (scope evaluationScope) deferred(expr hcl.Expression) bool {
	if hcljson.IsJSONExpression(expr) {
		reader := expressionReader{files: scope.files}

		return reader.anyJSONChild(expr, scope.deferred)
	}

	node, ok := expr.(hclsyntax.Node)
	if !ok {
		return false
	}

	var sampled bool

	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		if call, ok := child.(*hclsyntax.FunctionCallExpr); ok {
			switch strings.TrimPrefix(call.Name, "core::") {
			case "uuid", "timestamp", "bcrypt", "templatefile", "templatestring":
				sampled = true
			}
		}

		return nil
	})

	if sampled || scope.bindsIterator("local", expr) {
		return sampled
	}

	// Variables omits references shadowed by a comprehension iterator.
	for _, ref := range expr.Variables() {
		if len(ref) < 2 || ref.RootName() != "local" {
			continue
		}

		name, ok := ref[1].(hcl.TraverseAttr)
		if !ok || scope.locals[name.Name] == nil {
			continue
		}

		if _, found := scope.deferredLocals[name.Name]; !found {
			// Module local definitions see only other module bindings.
			scope.iterators = nil
			scope.deferredLocals[name.Name] = true // a cyclic local cannot supply evidence
			scope.deferredLocals[name.Name] = scope.deferred(scope.locals[name.Name].Expr)
		}

		if scope.deferredLocals[name.Name] {
			return true
		}
	}

	return false
}

// Native template expressions embedded in JSON have synthetic source ranges.
// Inspect the decoded syntax for function calls and external dependencies.
func (reader expressionReader) anyJSONChild(expr hcl.Expression, match func(hcl.Expression) bool) bool {
	if template, ok := reader.decodedTemplate(expr.Range()); ok {
		return template != nil && match(template)
	}

	pairs, _ := hcl.ExprMap(expr)
	for _, pair := range pairs {
		if match(pair.Key) || match(pair.Value) {
			return true
		}
	}

	elems, _ := hcl.ExprList(expr)

	return slices.ContainsFunc(elems, match)
}

// A compound that depends on a deferred call has not been evaluated. Direct
// uuid() and timestamp() calls do supply a string before its contents are known.
func deferredInput(expr hcl.Expression) (cty.Value, bool) {
	call, ok := unwrapValue(expr).(*hclsyntax.FunctionCallExpr)
	if ok && len(call.Args) == 0 && !call.ExpandFinal {
		switch strings.TrimPrefix(call.Name, "core::") {
		case "uuid", "timestamp":
			return cty.UnknownVal(cty.String).RefineNotNull(), true
		}
	}

	return cty.NilVal, false
}
