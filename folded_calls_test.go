package main

import (
	"testing"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

func TestRecoveryInFilteredComprehension(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, source string
		reachable    bool
	}{
		{"excluded nested body", "[for i in var.outer : [for j in var.inner : can(j.value)] if false]", false},
		{"excluded key", "{for i in var.outer : tostring(can(i.value)) => i if false}", false},
		{"live filter", "[for i in var.outer : i if can(i.value)]", true},
		{"live collection", "[for i in [for j in var.inner : can(j.value)] : i if false]", true},
		{"unknown filter", "[for i in var.outer : can(i.value) if var.keep]", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			expr, diags := hclsyntax.ParseExpression([]byte(test.source), "main.tf", hcl.InitialPos)
			if diags.HasErrors() {
				t.Fatal(diags)
			}

			// No iterator bindings are available. A reachable catch needs
			// conservative evaluation, while an excluded body needs none.
			reader := expressionReader{checkingHost: true}
			if got := reader.usesRecovery(expr, nil); got != test.reachable {
				t.Errorf("possible folded catch = %t, want %t", got, test.reachable)
			}
		})
	}
}
