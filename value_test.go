package main

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// The same selected member can answer a scalar validation and locate it in source.
// Only the host can evaluate this function with each.key bound. Its neighbour
// remains unknown and the local reference is the location of this use.
func TestSelectedMemberRetainsValueAndSource(t *testing.T) {
	t.Parallel()

	const (
		origin = `[{ label = upper(each.key), sibling = var.pending }]`
		use    = "local.field"
	)

	expr, diags := hclsyntax.ParseExpression([]byte(origin), "origin.tf", hcl.InitialPos)
	if diags.HasErrors() {
		t.Fatal(diags)
	}

	host := cty.TupleVal([]cty.Value{cty.ObjectVal(map[string]cty.Value{
		"label": cty.StringVal("ARTICLE"), "sibling": cty.UnknownVal(cty.String),
	})})
	reader := expressionReader{}
	useRange := hcl.Range{Filename: "use.tf", Start: hcl.InitialPos, End: hcl.Pos{Line: 1, Column: len(use) + 1, Byte: len(use)}}
	list := reader.read(sourceExpr{expr: expr, bound: host, use: &useRange})
	obj := reader.read(list.child(list.elements[0]))
	label := obj.member("label")

	value, ok := label.value(reader)
	if !ok || !value.RawEquals(cty.StringVal("ARTICLE")) || label.use == nil || *label.use != useRange || string(label.expr.Range().SliceBytes([]byte(origin))) != "upper(each.key)" {
		t.Fatalf("selected label: value=%#v, definition=%v, use=%v", value, label.expr.Range(), label.use)
	}

	sibling, ok := obj.member("sibling").value(reader)
	if !ok || sibling.IsKnown() {
		t.Fatalf("sibling = %#v", sibling)
	}
}
