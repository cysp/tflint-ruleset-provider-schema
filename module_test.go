package main

import (
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terraform-linters/tflint-plugin-sdk/helper"
)

func TestResourceSchema(t *testing.T) {
	t.Parallel()

	const source = `
terraform {
  required_providers {
    branded = { source = "unused/first", source = "vendor/platform" }
    custom = { source = no_such_function() }
    legacy = "~> 1.0"
    mismatch = { source = var.source_address }
  }
}
variable "source_address" {
  const   = true
  default = "vendor/other"
}
resource "branded_item" "declared" {}
resource "branded_item" "alias" { provider = custom.west }
resource "branded_item" "local" { provider = custom }
resource "branded_item" "quoted" { provider = " custom . west " }
resource "random_id" "implicit" {}
resource "legacy_item" "constraint" {}
resource "terraform_data" "builtin" {}
resource "unique_item" "mismatch" { provider = mismatch }
`

	mod, err := readModule(helper.TestRunner(t, map[string]string{
		"main.tf":          source,
		"override.tf.json": `{"terraform":{"required_providers":{"custom":{"source":"Registry.Example.org/Team/Custom"}}}}`,
	}))
	if err != nil {
		t.Fatal(err)
	}

	provider := func(types ...string) *tfjson.ProviderSchema {
		resources := make(map[string]*tfjson.Schema)
		for _, typ := range types {
			resources[typ] = &tfjson.Schema{Block: &tfjson.SchemaBlock{}}
		}

		return &tfjson.ProviderSchema{ResourceSchemas: resources}
	}
	schemas := map[string]*tfjson.ProviderSchema{
		"registry.terraform.io/vendor/platform":  provider("branded_item", "unique_item"),
		"registry.example.org/team/custom":       provider("branded_item"),
		"registry.terraform.io/hashicorp/random": provider("random_id"),
		"registry.terraform.io/hashicorp/legacy": provider("legacy_item"),
		"terraform.io/builtin/terraform":         provider("terraform_data"),
	}

	for name, address := range map[resourceName]string{
		{"branded_item", "declared"}:  "registry.terraform.io/vendor/platform",
		{"branded_item", "alias"}:     "registry.example.org/team/custom",
		{"branded_item", "local"}:     "registry.example.org/team/custom",
		{"branded_item", "quoted"}:    "registry.example.org/team/custom",
		{"random_id", "implicit"}:     "registry.terraform.io/hashicorp/random",
		{"legacy_item", "constraint"}: "registry.terraform.io/hashicorp/legacy",
		{"terraform_data", "builtin"}: "terraform.io/builtin/terraform",
		{"unique_item", "mismatch"}:   "",
	} {
		resource, ok := mod.resources[name]
		if !ok {
			t.Fatalf("missing resource %v", name)
		}

		got := mod.resourceSchema(name.typ, resource.provider, schemas)

		var want *tfjson.SchemaBlock
		if address != "" {
			want = schemas[address].ResourceSchemas[name.typ].Block
		}

		if got != want {
			t.Errorf("%v: got block %p, want %p (provider %q)", name, got, want, address)
		}
	}
}
