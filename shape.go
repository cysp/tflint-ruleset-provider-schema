package main

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
)

// A shared definition supplies the expression. Its consumer owns the diagnostic.
type sourceExpr struct {
	expr hcl.Expression
	use  *hcl.Range
}

// Read one level at a time. The provider schema determines which children matter.
type shape struct {
	items    []objectItem
	elements []hcl.Expression
	use      *hcl.Range // overrides descendant locations at a shared use or JSON string
	present  map[string]bool
	complete bool // every object key is known
}

func (s shape) members(yield func(objectItem) bool) {
	for _, item := range s.items {
		if s.use != nil {
			item.keyRange = *s.use
			item.value.use = s.use
		}

		if !yield(item) {
			return
		}
	}
}

func (s shape) indexedElements(yield func(int, sourceExpr) bool) {
	for i, expr := range s.elements {
		if !yield(i, sourceExpr{expr: expr, use: s.use}) {
			return
		}
	}
}

type expressionReader struct {
	files    map[string]*hcl.File
	locals   hcl.Attributes
	resolved map[string]shape
}

func (reader expressionReader) read(source sourceExpr) shape {
	value := reader.inspect(source.expr)
	if source.use != nil {
		value.use = source.use
	}

	return value
}

func (reader expressionReader) inspect(expr hcl.Expression) shape {
	expr = unwrapValue(expr)

	pairs, diags := hcl.ExprMap(expr)
	if !diags.HasErrors() {
		return literalObject(expr, pairs)
	}

	list, diags := hcl.ExprList(expr)
	if !diags.HasErrors() {
		return shape{elements: list}
	}

	if hcljson.IsJSONExpression(expr) {
		return reader.jsonValue(expr.Range())
	}

	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok && !call.ExpandFinal && (call.Name == "merge" || call.Name == "core::merge") {
		return reader.merge(call.Args)
	}

	// Terraform merge ignores null arguments.
	if literal, ok := expr.(*hclsyntax.LiteralValueExpr); ok && literal.Val.IsNull() {
		return shape{complete: true}
	}

	return reader.local(expr)
}

// Decode the authored template directly. Evaluating a JSON string with a nil
// HCL context passes it through cty, which NFC-normalizes identifiers inside it.
func (reader expressionReader) jsonValue(span hcl.Range) shape {
	file := reader.files[span.Filename]
	if file == nil || !span.CanSliceBytes(file.Bytes) {
		return shape{}
	}

	var template *string

	err := json.Unmarshal(span.SliceBytes(file.Bytes), &template)
	if err != nil {
		return shape{}
	}

	if template == nil {
		return shape{complete: true}
	}

	expr, diags := hclsyntax.ParseTemplate([]byte(*template), span.Filename, hcl.InitialPos)

	wrap, ok := expr.(*hclsyntax.TemplateWrapExpr)
	if diags.HasErrors() || !ok {
		return shape{}
	}

	// Escapes make decoded offsets unreliable. Report at the enclosing string.
	return reader.read(sourceExpr{expr: wrap.Wrapped, use: &span})
}

func (reader expressionReader) local(expr hcl.Expression) shape {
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
		value = reader.inspect(reader.locals[name.Name].Expr)
		reader.resolved[name.Name] = value
	}

	value.use = expr.Range().Ptr()

	return value
}

func (reader expressionReader) merge(args []hclsyntax.Expression) shape {
	result := shape{complete: true, present: map[string]bool{}}

	for _, arg := range slices.Backward(args) {
		operand := reader.inspect(arg)
		for item := range operand.members {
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
