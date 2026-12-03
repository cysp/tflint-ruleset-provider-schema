package main

import (
	"slices"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/tryfunc"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

func TestTryInShadowedTraversal(t *testing.T) {
	t.Parallel()

	const source = `[for local in var.records : try(local.visibility.status, { fallback = true })]`

	expr, diags := hclsyntax.ParseExpression([]byte(source), "main.tf", hcl.InitialPos)
	if diags.HasErrors() {
		t.Fatal(diags)
	}

	ctx := &hcl.EvalContext{Variables: map[string]cty.Value{
		"local": cty.ObjectVal(map[string]cty.Value{"visibility": cty.EmptyObjectVal}),
		"var":   cty.ObjectVal(map[string]cty.Value{"records": cty.DynamicVal.Mark("sensitive")}),
	}}
	reader := expressionReader{eval: func(part hcl.Expression) (cty.Value, bool) {
		value, diags := part.Value(ctx)

		return value, !diags.HasErrors()
	}}

	if !reader.protectedLookup(expr) {
		t.Fatal("the unrelated module local decided a lookup on the protected iterator")
	}
}

func TestProtectedAlternatives(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, source string
		want         []string
	}{
		{"try opaque", "try(jsondecode(var.selector), { shared = 1 })", nil},
		{"try literal", "try({ shared = tonumber(var.selector), first = 0 }, { shared = 1, second = 0 })", []string{"shared"}},
		{"try map", "try(tomap({ shared = tonumber(var.selector) }), { shared = 0 })", []string{"shared"}},
		{"try protected member", "try(var.entries.selected, { fallback_only = 1 })", nil},
		{"overwritten fallible value", "try({ first = tonumber(var.selector), first = 0 }, { second = 0 })", nil},
		{"shared key before unreachable fallback", "try({ shared = tonumber(var.selector), shared = 0 }, { shared = 1 }, { other = 0 })", []string{"shared"}},
		{"conditional literal", "can(tonumber(var.selector)) ? { shared = tonumber(var.selector) } : { shared = 1 }", []string{"shared"}},
		{"conditional map", "can(tonumber(var.selector)) ? tomap({ shared = tonumber(var.selector) }) : tomap({ shared = 1 })", []string{"shared"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			expr, diags := hclsyntax.ParseExpression([]byte(test.source), "main.tf", hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}

			for _, input := range []string{"123", "other"} {
				entries := cty.EmptyObjectVal
				if input == "123" {
					entries = cty.ObjectVal(map[string]cty.Value{"selected": cty.EmptyObjectVal})
				}

				ctx := &hcl.EvalContext{
					Variables: map[string]cty.Value{"var": cty.ObjectVal(map[string]cty.Value{
						"selector": cty.StringVal(input).Mark("sensitive"),
						"entries":  entries.Mark("sensitive"),
					})},
					Functions: map[string]function.Function{
						"tonumber": stdlib.MakeToFunc(cty.Number), "tomap": stdlib.MakeToFunc(cty.Map(cty.DynamicPseudoType)),
						"jsondecode": stdlib.JSONDecodeFunc, "can": tryfunc.CanFunc, "try": tryfunc.TryFunc,
					},
				}
				reader := expressionReader{eval: func(expr hcl.Expression) (cty.Value, bool) {
					value, diags := expr.Value(ctx)

					return value, !diags.HasErrors()
				}}

				selected, diags := expr.Value(ctx)
				if diags.HasErrors() {
					t.Fatal(diags)
				}

				var got []string

				reader.checkType(sourceExpr{expr: expr, bound: selected}, cty.EmptyObject, func(key, _ string, span hcl.Range) {
					got = append(got, key)
					if span != expr.Range() {
						t.Errorf("input %s reported %s at %s, want %s", input, key, span, expr.Range())
					}
				})

				if !slices.Equal(got, test.want) {
					t.Errorf("input %s reported %v, want %v", input, got, test.want)
				}
			}
		})
	}
}
