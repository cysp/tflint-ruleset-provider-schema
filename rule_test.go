package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/helper"
)

func TestRuleRefreshesSchemaOnReinspection(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX shell as the Terraform CLI")
	}

	bin, err := filepath.Abs("testdata/module/bin")
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()
	other := t.TempDir()
	rule := new(discardedAttributeRule)

	for _, inspection := range []struct {
		dir        string
		field      string
		wantIssues int
	}{
		{root, "old", 1},
		{root, "new", 0},
		{other, "old", 1},
	} {
		src := `{
          "format_version": "1.0",
          "provider_schemas": {
            "registry.terraform.io/hashicorp/demo": {
              "resource_schemas": {
                "demo_test": {"block": {"attributes": {"settings": {"type": ["object", {"` + inspection.field + `": "string"}]}}}}
              }
            }
          }
        }`

		err := os.WriteFile(filepath.Join(inspection.dir, "schema.json"), []byte(src), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		runner := helper.TestRunner(t, map[string]string{
			filepath.Join(inspection.dir, "main.tf"): `resource "demo_test" "example" { settings = { new = "value" } }`,
		})

		err = rule.Check(runner)
		if err != nil {
			t.Fatal(err)
		}

		if got := len(runner.Issues); got != inspection.wantIssues {
			t.Fatalf("installed schema field %q: got %d issues, want %d", inspection.field, got, inspection.wantIssues)
		}
	}
}
