package main

import (
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terraform-linters/tflint-plugin-sdk/helper"
	"github.com/zclconf/go-cty/cty"
)

func TestExpandedArgumentRetainsInstanceOrdinal(t *testing.T) {
	t.Parallel()

	// The SDK returns one block per instance. A partial escape override
	// can leave the first without the requested field.
	runner := helper.TestRunner(t, map[string]string{"main.tf": `
resource "demo_item" "example" {}
resource "demo_item" "example" {
  _ { options = "second" }
}
`})
	inspection := newResourceInspection(runner, &tfjson.SchemaBlock{
		Attributes: map[string]*tfjson.SchemaAttribute{"options": {AttributeType: cty.String, Optional: true}},
	})

	bodies := inspection.expandedResources("demo_item", bindingRequest{attr: "options"})["example"]
	if len(bodies) != 2 || bodies[0].Attributes["options"] != nil || bodies[1].Attributes["options"] == nil {
		t.Fatalf("expected an absent first argument and a present second argument, got %v", bodies)
	}

	value, diags := bodies[1].Attributes["options"].Expr.Value(nil)
	if diags.HasErrors() || !value.RawEquals(cty.StringVal("second")) {
		t.Fatalf("second argument = %#v, diagnostics = %s", value, diags)
	}
}
