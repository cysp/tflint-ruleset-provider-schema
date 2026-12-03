package main

import (
	"path/filepath"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/helper"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

type countingModuleRunner struct {
	tflint.Runner

	expansions int
}

func (runner *countingModuleRunner) GetModuleContent(schema *hclext.BodySchema, options *tflint.GetModuleContentOption) (*hclext.BodyContent, error) {
	runner.expansions++

	return runner.Runner.GetModuleContent(schema, options) //nolint:wrapcheck // The counting wrapper preserves the SDK response.
}

func TestModuleCallsShareHostExpansion(t *testing.T) {
	t.Parallel()

	runner := &countingModuleRunner{Runner: helper.TestRunner(t, map[string]string{"main.tf": `
module "first" {
  source   = "./child"
  for_each = { x = { extra = true } }
  options  = each.value
}
module "second" {
  source   = "./child"
  for_each = { x = { omitted = true } }
  options  = each.value
}
`})}

	mod, err := readModule(runner)
	if err != nil {
		t.Fatal(err)
	}

	groups, err := moduleBlockGroups(mod.files)
	if err != nil {
		t.Fatal(err)
	}

	root, err := filepath.Abs("testdata/conversions")
	if err != nil {
		t.Fatal(err)
	}

	issues := discardedAttributes{}

	err = declarations(groups).checkCalls(root, moduleScope(runner, mod), runner, issues.report)
	if err != nil {
		t.Fatal(err)
	}

	if runner.expansions != 1 || len(issues) != 1 {
		t.Fatalf("host expansions = %d, findings = %v", runner.expansions, issues)
	}

	for issue := range issues {
		if issue.name != "extra" || issue.at.Start.Line != 5 {
			t.Fatalf("incorrect module binding: %+v", issue)
		}
	}
}
