package main

import (
	"slices"
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/zclconf/go-cty/cty"
)

func TestObjectKeys(t *testing.T) {
	t.Parallel()

	child := cty.Object(map[string]cty.Type{"field": cty.Bool})
	for _, testCase := range []struct {
		name   string
		json   bool
		typ    cty.Type
		source string
		want   []string
	}{
		{
			name: "literal key forms",
			typ:  cty.Object(map[string]cty.Type{"good": cty.String}),
			source: `({
				good = var.unknown
				("quoted") = var.unknown
				(var.key) = "dynamic"
				(true ? "a" : "b") = "computed"
				(-var.number) = "computed"
				"${var.key}" = "interpolated"
				1 = "numeric key"
			})`,
			want: []string{`("quoted")`, "1"},
		},
		{
			name:   "native map in a single interpolation",
			typ:    cty.Map(child),
			source: `"${{ before = { earlier = true }, (var.key) = { middle = true }, after = { later = var.unknown } }}"`,
			want:   []string{"later"},
		},
		{
			name:   "equivalent numeric and string keys",
			typ:    cty.Map(child),
			source: `{ "-1" = { shadowed = true }, -1.0 = { later = true } }`,
			want:   []string{"later"},
		},
		{
			name:   "canonically equivalent bare keys",
			typ:    cty.Map(child),
			source: "{ e\u0301 = { earlier = true }, \u00e9 = { later = true } }",
			want:   []string{"later"},
		},
		{
			name:   "native object",
			typ:    cty.Object(map[string]cty.Type{"before": child}),
			source: `{ before = { earlier = true }, surplus = var.unknown, (var.key) = {} }`,
			want:   []string{"surplus"},
		},
		{
			name:   "merge replaces whole nested objects",
			typ:    cty.Map(child),
			source: `core::merge({ a = { lost = true } }, merge({ b = { kept = var.unknown } }, { a = { field = true } }), null)`,
			want:   []string{"kept"},
		},
		{
			name:   "unknown merge operand can replace earlier map values",
			typ:    cty.Map(child),
			source: `merge({ a = { uncertain = true } }, var.map, { b = { definite = true } })`,
			want:   []string{"definite"},
		},
		{
			name:   "known surplus key survives unknown merge operand",
			typ:    child,
			source: `merge({ extra = var.value }, { (var.key) = true })`,
			want:   []string{"extra"},
		},
		{
			name:   "expanded merge replaces earlier nested objects in order",
			typ:    cty.Map(child),
			source: `core::merge({ a = { lost = true } }, [{ a = { also_lost = true } }, null, { a = { kept = var.value } }]...)`,
			want:   []string{"kept"},
		},
		{
			name:   "unknown expansion may replace values but cannot remove keys",
			typ:    cty.Object(map[string]cty.Type{"a": child}),
			source: `merge({ a = { uncertain = true }, extra = true }, var.operands...)`,
			want:   []string{"extra"},
		},
		{
			name:   "JSON string containing a traversal is literal",
			json:   true,
			typ:    child,
			source: `"merge({ extra = true })"`,
		},
		{
			name:   "JSON rejects collisions",
			json:   true,
			typ:    cty.Map(child),
			source: `{"before":{"earlier":true},"${var.key}":{"middle":true},"after":{"later":true}}`,
			want:   []string{`"earlier"`, `"later"`, `"middle"`},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			src := []byte(testCase.source)

			var (
				expr  hcl.Expression
				diags hcl.Diagnostics
			)
			if testCase.json {
				expr, diags = hcljson.ParseExpression(src, "main.tf.json")
			} else {
				expr, diags = hclsyntax.ParseExpression(src, "main.tf", hcl.InitialPos)
			}

			if diags.HasErrors() {
				t.Fatal(diags)
			}

			var spans []string

			reader := expressionReader{files: map[string]*hcl.File{expr.Range().Filename: {Bytes: src}}}

			reader.checkAttribute(sourceExpr{expr: expr}, &tfjson.SchemaAttribute{AttributeType: testCase.typ}, func(_, _ string, at hcl.Range) {
				spans = append(spans, string(at.SliceBytes(src)))
			})

			slices.Sort(spans)

			if !slices.Equal(spans, testCase.want) {
				t.Fatalf("reported key spans = %q, want %q", spans, testCase.want)
			}
		})
	}
}

func TestSuggestion(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, typo    string
		present       map[string]bool
		readOnlyValid bool
		want          string
	}{
		{"two writable nearest", "valud", nil, false, ""},
		{"one nearest writable", "valud", nil, true, "value"},
		{"one nearest absent", "valud", map[string]bool{"valid": true}, false, "value"},
		{"nearest already set", "valux", map[string]bool{"value": true}, false, ""},
		{"nearest read-only", "valix", nil, true, ""},
		{"distant fields", "unrelated", nil, false, ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			fields := map[string]*tfjson.SchemaAttribute{
				"valid": {Optional: !testCase.readOnlyValid, Computed: testCase.readOnlyValid},
				"value": {Optional: true, Computed: true},
			}
			if got := suggestion(testCase.typo, fields, testCase.present, writableAttribute); got != testCase.want {
				t.Errorf("suggestion(%q) = %q, want %q", testCase.typo, got, testCase.want)
			}
		})
	}
}
