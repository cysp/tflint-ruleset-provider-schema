package main

import (
	"slices"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

func TestSelectedMembers(t *testing.T) {
	t.Parallel()

	inputs := cty.ObjectVal(map[string]cty.Value{
		"key":        cty.UnknownVal(cty.String),
		"index":      cty.UnknownVal(cty.Number),
		"include":    cty.UnknownVal(cty.Bool),
		"protected":  cty.StringVal("a").Mark("sensitive"),
		"first_set":  cty.SetVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{"surplus": cty.True})}),
		"second_set": cty.SetVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{"surplus": cty.False})}),
		"empty_tail": cty.EmptyTupleVal.Mark("sensitive"),
	})
	target := cty.Object(map[string]cty.Type{"omitted": cty.Bool})

	for _, test := range []struct {
		name, source string
		typ          cty.Type
		want         []string
	}{
		{"nested shared local", "local.delivery.internal", target, []string{"local.delivery.internal"}},
		{"expanded shared tuple", "merge({}, local.operands...)", target, []string{"local.operands"}},
		{"marked empty expansion cannot establish a nested winner", "merge({ inner = { surplus = true } }, var.empty_tail...).inner", target, nil},
		{"nested shared index", "local.delivery[\"internal\"]", target, []string{"local.delivery[\"internal\"]"}},
		{"arbitrary receiver", "merge({}, { internal = { surplus = true } }).internal", target, []string{"surplus"}},
		{"positional selector", "[{}, { surplus = true }][1]", target, []string{"surplus"}},
		{"computed index", "[{}, { surplus = true }][1-0]", target, []string{"surplus"}},
		{"known conditional", "false ? { omitted = true } : { surplus = true }", target, []string{"surplus"}},
		{"unknown conditional intersection", "var.include ? { surplus = true, a = true } : { surplus = false, b = false }", target, []string{"var.include ? { surplus = true, a = true } : { surplus = false, b = false }"}},
		{"ambiguous conditional", "var.include ? { surplus = true } : { omitted = true }", target, nil},
		{"unknown selector intersection", "[{ surplus = true, a = true }, { surplus = false, b = false }][var.index]", target, []string{"[{ surplus = true, a = true }, { surplus = false, b = false }][var.index]"}},
		{"ambiguous selector", "local.delivery[var.key]", target, nil},
		{"nested intersection", "[[{ surplus = true }], [{ surplus = false }, { other = true }]][var.index]", cty.List(target), []string{"[[{ surplus = true }], [{ surplus = false }, { other = true }]][var.index]"}},
		{"guaranteed set element", "var.include ? var.first_set : var.second_set", cty.Set(target), []string{"var.include ? var.first_set : var.second_set"}},
		{"possible null", "[{ surplus = true }, null][var.index]", target, nil},
		{"protected choice", "{ a = { private = true }, b = { field = true } }[var.protected]", target, nil},
		{"protected choice common key", "{ a = { public = true, one = true }, b = { public = true, two = true } }[var.protected]", target, []string{"{ a = { public = true, one = true }, b = { public = true, two = true } }[var.protected]"}},
		{"key generated with protected choice", "{ ({ a = \"private\", b = \"field\" }[var.protected]) = true }", target, nil},
		{"key generated through local alias", "{ (local.key_alias) = true }", target, nil},
		{"protected iterator selects key", `[for k in [var.protected] : { ({ a = "private", b = "second" }[k]) = true }]`, cty.List(target), nil},
		{"public iterator selects key", `[for k in ["a"] : { ({ a = "public", b = "second" }[k]) = true }]`, cty.List(target), []string{`({ a = "public", b = "second" }[k])`}},
		{"filtered map with protected field value", `{for k in ["first", "second"] : k => { surplus = {a = true}[var.protected] } if k == "first"}`, cty.Map(target), []string{"surplus"}},
		{"grouped objects with protected field values", `{for k in ["one", "two"] : "group" => { surplus = {a = k}[var.protected] }...}`, cty.Map(cty.List(target)), []string{"surplus", "surplus"}},
		{"protected generated filter", `[for k in [var.protected] : { surplus = true } if {a = true, b = false}[k]]`, cty.List(target), nil},
		{"protected generated map key", `{for k in [var.protected] : {a = "first", b = "second"}[k] => { omitted = true }}`, target, nil},
		{"protected choice of generated value", `{for local in [{nested = {omitted = true}, unused = uuid()}] : "a" => local.nested}[var.protected]`, target, nil},
		{"nested iterators in one generated key", `[for outer in ["surplus"] : [for inner in ["surplus"] : { (inner == outer ? "surplus" : "omitted") = {a = true}[var.protected] }][0]]`, cty.List(target), []string{`(inner == outer ? "surplus" : "omitted")`}},
		{"shadowed selection", "merge({ inner = { surplus = true } }, var.overrides).inner", target, nil},
		{"cycle through selected member", "local.recursive.inner", target, nil},
		{"invalid index", "[{ surplus = true }][-1]", target, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			parse := func(source string) hcl.Expression {
				t.Helper()

				expr, diags := hclsyntax.ParseExpression([]byte(source), "main.tf", hcl.InitialPos)
				if diags.HasErrors() {
					t.Fatal(diags)
				}

				return expr
			}

			delivery := parse("{ internal = { surplus = true }, public = { omitted = true } }")
			context := &hcl.EvalContext{
				Functions: map[string]function.Function{"merge": stdlib.MergeFunc},
				Variables: map[string]cty.Value{"var": inputs, "local": cty.ObjectVal(map[string]cty.Value{
					"key_alias": cty.StringVal("private"),
					"nested":    cty.ObjectVal(map[string]cty.Value{"surplus": cty.True}),
				})},
			}
			reader := expressionReader{
				locals: hcl.Attributes{
					"delivery":  {Expr: delivery},
					"operands":  {Expr: parse("[{}, local.delivery.internal]")},
					"key_alias": {Expr: parse(`{ a = "private", b = "field" }[var.protected]`)},
					"recursive": {Expr: parse("{ inner = local.recursive.inner }")},
				},
				resolved: map[string]shape{},
				eval: func(expr hcl.Expression) (cty.Value, bool) {
					value, diags := expr.Value(context)

					return value, !diags.HasErrors()
				},
			}

			var spans []string

			source := sourceExpr{expr: parse(test.source)}
			source.bound, _ = reader.value(source.expr)
			reader.checkAttribute(source, &tfjson.SchemaAttribute{AttributeType: test.typ},
				func(_, _ string, at hcl.Range) {
					spans = append(spans, string(at.SliceBytes([]byte(test.source))))
				})

			if !slices.Equal(spans, test.want) {
				t.Fatalf("reported spans = %q, want %q", spans, test.want)
			}
		})
	}
}
