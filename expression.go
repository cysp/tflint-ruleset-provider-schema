package main

import (
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

type objectItem struct {
	name     string
	literal  bool
	keyRange hcl.Range
	value    sourceExpr // empty if a later key could replace the value
}

func (reader expressionReader) literalObject(expr hcl.Expression, pairs []hcl.KeyValuePair) shape {
	native := !hcljson.IsJSONExpression(expr)
	present := make(map[string]bool, len(pairs))
	items := make([]objectItem, 0, len(pairs))
	laterComputed := false

	for i, pair := range slices.Backward(pairs) {
		name, literal := reader.objectKey(pair.Key)
		if native && literal && present[name] {
			continue
		}

		value := pair.Value
		// Native HCL keeps the last assignment. JSON rejects colliding keys.
		if native && (laterComputed || !literal && i < len(pairs)-1) {
			value = nil
		}

		if literal {
			present[name] = true
		} else {
			laterComputed = true
		}

		items = append(items, objectItem{name, literal, pair.Key.Range(), sourceExpr{expr: value}})
	}

	slices.Reverse(items)

	return shape{items: items, present: present, complete: !laterComputed}
}

func (reader expressionReader) objectKey(expr hcl.Expression) (string, bool) {
	if name, ok := literalKey(expr); ok {
		return name, true
	}

	// User-supplied key names can be marked sensitive or ephemeral even when
	// the associated value is public.
	return reader.alternative(expr).keyName()
}

func (result alternativeResults) keyName() (string, bool) {
	val := result.value()

	if !result.guaranteed || val.IsMarked() || !val.IsKnown() || val.IsNull() {
		return "", false
	}

	name, err := convert.Convert(val, cty.String)
	if err != nil {
		return "", false
	}

	return name.AsString(), true
}

func literalKey(expr hcl.Expression) (string, bool) {
	var value cty.Value

	// An unparenthesized identifier in key position is a literal, even if a
	// variable with that name exists. All other keys must be literal syntax.
	switch key := expr.(type) {
	case *hclsyntax.ObjectConsKeyExpr:
		if !key.ForceNonLiteral {
			if keyword := hcl.ExprAsKeyword(key.Wrapped); keyword != "" {
				return cty.NormalizeString(keyword), true
			}
		}

		return literalKey(key.Wrapped)
	case *hclsyntax.ParenthesesExpr:
		return literalKey(key.Expression)
	case *hclsyntax.LiteralValueExpr:
		value = key.Val
	case *hclsyntax.UnaryOpExpr:
		// HCL parses a negative number as a negation of a numeric literal.
		operand, ok := unparenthesize(key.Val).(*hclsyntax.LiteralValueExpr)
		if key.Op != hclsyntax.OpNegate || !ok || operand.Val.Type() != cty.Number {
			return "", false
		}

		value = operand.Val.Negate()
	default:
		return literalString(expr)
	}

	if value.IsNull() {
		return "", false
	}

	name, err := convert.Convert(value, cty.String)
	if err != nil {
		return "", false
	}

	return name.AsString(), true
}

//nolint:ireturn // Parentheses can enclose any HCL expression.
func unparenthesize(expr hcl.Expression) hcl.Expression {
	for {
		parens, ok := expr.(*hclsyntax.ParenthesesExpr)
		if !ok {
			return expr
		}

		expr = parens.Expression
	}
}

//nolint:ireturn // A single interpolation preserves the enclosed value's type.
func unwrapValue(expr hcl.Expression) hcl.Expression {
	for {
		expr = unparenthesize(expr)

		wrap, ok := expr.(*hclsyntax.TemplateWrapExpr)
		if !ok {
			return expr
		}

		expr = wrap.Wrapped
	}
}

func literalString(expr hcl.Expression) (string, bool) {
	if hcljson.IsJSONExpression(expr) {
		// A nil context exposes the JSON-decoded template source.
		raw, diags := expr.Value(nil)
		if diags.HasErrors() || raw.IsNull() || raw.Type() != cty.String {
			return "", false
		}

		r := expr.Range()

		template, diags := hclsyntax.ParseTemplate([]byte(raw.AsString()), r.Filename, r.Start)
		if diags.HasErrors() {
			return "", false
		}

		expr = template
	}

	template, ok := unparenthesize(expr).(*hclsyntax.TemplateExpr)
	if !ok || !template.IsStringLiteral() {
		return "", false
	}

	value, _ := template.Value(nil)

	return value.AsString(), true
}
