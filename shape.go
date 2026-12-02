package main

import (
	"maps"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/zclconf/go-cty/cty"
)

// A shared definition supplies the expression. Its consumer owns the diagnostic.
type sourceExpr struct {
	expr hcl.Expression
	use  *hcl.Range
}

// Read one level at a time. The provider schema determines which children matter.
type shape struct {
	elements []sourceExpr
	items    []objectItem
	present  map[string]bool
	complete bool // every object key is known
}

// Keep cached definitions reusable across consumers with different ranges.
func (s shape) atUse(use *hcl.Range) shape {
	if use == nil {
		return s
	}

	s.items = slices.Clone(s.items)
	for i := range s.items {
		s.items[i].keyRange = *use
		s.items[i].value.use = use
	}

	s.elements = slices.Clone(s.elements)
	for i := range s.elements {
		s.elements[i].use = use
	}

	return s
}

type expressionReader struct {
	locals   hcl.Attributes
	resolved map[string]shape
}

func (reader expressionReader) read(source sourceExpr) shape {
	expr := unwrapValue(source.expr)

	pairs, diags := hcl.ExprMap(expr)
	if !diags.HasErrors() {
		return literalObject(expr, pairs).atUse(source.use)
	}

	list, diags := hcl.ExprList(expr)
	if !diags.HasErrors() {
		result := shape{elements: make([]sourceExpr, len(list))}
		for i, child := range list {
			result.elements[i] = sourceExpr{expr: child, use: source.use}
		}

		return result
	}

	if hcljson.IsJSONExpression(expr) {
		// In a JSON value position only a single interpolation can supply an
		// object or collection. Escapes make its decoded offsets unreliable.
		raw, diags := expr.Value(nil)
		if !diags.HasErrors() && raw.IsNull() {
			return shape{complete: true}
		}

		if diags.HasErrors() || raw.Type() != cty.String {
			return shape{}
		}

		template, diags := hclsyntax.ParseTemplate([]byte(raw.AsString()), expr.Range().Filename, hcl.InitialPos)

		wrap, ok := template.(*hclsyntax.TemplateWrapExpr)
		if diags.HasErrors() || !ok {
			return shape{}
		}

		if source.use == nil {
			source.use = expr.Range().Ptr()
		}

		source.expr = wrap.Wrapped

		return reader.read(source)
	}

	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok && !call.ExpandFinal && (call.Name == "merge" || call.Name == "core::merge") {
		return reader.merge(call.Args).atUse(source.use)
	}

	// Terraform merge ignores null arguments.
	if literal, ok := expr.(*hclsyntax.LiteralValueExpr); ok && literal.Val.IsNull() {
		return shape{complete: true}
	}

	return reader.local(expr, source.use)
}

func (reader expressionReader) local(expr hcl.Expression, use *hcl.Range) shape {
	traversal, diags := hcl.AbsTraversalForExpr(expr)
	if diags.HasErrors() || len(traversal) != 2 || traversal.RootName() != "local" {
		return shape{}
	}

	name, ok := traversal[1].(hcl.TraverseAttr)
	if !ok || reader.locals[name.Name] == nil {
		return shape{}
	}

	value, ok := reader.resolved[name.Name]
	if !ok {
		// An alias or merge may refer back to a local still being resolved.
		reader.resolved[name.Name] = shape{}
		value = reader.read(sourceExpr{expr: reader.locals[name.Name].Expr})
		reader.resolved[name.Name] = value
	}

	if use == nil {
		use = expr.Range().Ptr()
	}

	return value.atUse(use)
}

func (reader expressionReader) merge(args []hclsyntax.Expression) shape {
	result := shape{complete: true, present: map[string]bool{}}

	for _, arg := range slices.Backward(args) {
		operand := reader.read(sourceExpr{expr: arg})
		for _, item := range operand.items {
			if item.literal && result.present[item.name] {
				continue
			}

			if !item.literal && (!result.complete || len(result.present) > 0) {
				continue
			}

			if !result.complete {
				// A known key still exists even if a later operand replaces its value.
				item.value = sourceExpr{}
			}

			result.items = append(result.items, item)
		}

		maps.Copy(result.present, operand.present)
		result.complete = result.complete && operand.complete
	}

	return result
}
