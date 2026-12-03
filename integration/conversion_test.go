//go:build integration

package integration_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const galleryTypo = "ommitted" //nolint:misspell // The authored key from the gallery fixture.

const conversionRule = "provider_schema_discarded_typed_object_attribute"

func testConversions(t *testing.T) {
	t.Helper()
	root := fixture(t, "conversions")
	enableConversions(t, root, `var_files = ["staging.tfvars"]`)
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false")

	want := []string{
		"conversions/inputs.auto.tfvars.json:1,28-38",
		"conversions/main.tf:3,15-23",
		"conversions/main.tf:8,81-89",
		"conversions/main.tf:30,14-22",
		"conversions/overrides.tf:3,15-23",
		"conversions/overrides.tf:21,72-80",
		"conversions/settings.tf.json:5,20-30",
		"conversions/staging.tfvars:1,24-32",
		"conversions/terraform.tfvars:1,24-32",
	}

	t.Run("authored default with supplied input", func(t *testing.T) {
		t.Setenv("TF_VAR_options", `{"omitted":true}`)
		checkConversionLint(t, root, want)
	})

	for _, corrected := range []bool{false, true} {
		if corrected {
			for _, file := range []string{"main.tf", "overrides.tf", "override.tf", "settings.tf.json", "inputs.auto.tfvars.json", "terraform.tfvars", "staging.tfvars"} {
				path := filepath.Join(root, file)
				write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), galleryTypo, "omitted")))
			}

			want = nil
		}

		checkConversionLint(t, root, want)
		plan := terraformPlan(t, root)
		checkOutput(t, plan, "results", map[string]any{
			"variable": corrected, "optional": corrected, "assigned": corrected,
			"map_key": true, "missing": false,
		})
		checkOutput(t, plan, "typed", []any{map[string]any{"omitted": corrected}})
		checkOutput(t, plan, "widened", map[string]any{"omitted": corrected})
		checkOutput(t, plan, "widened_nested", corrected)
		checkOutput(t, plan, "overridden", false)
	}

	// An absent explicitly selected file must not pass CI as a clean inspection.
	err := os.Remove(filepath.Join(root, "staging.tfvars"))
	if err != nil {
		t.Fatal(err)
	}

	report := lint(t, root, 1)
	if len(report.Errors) != 1 || !strings.Contains(report.Errors[0].Message, "staging.tfvars") {
		t.Fatalf("missing assignment file: %+v", report)
	}
}

func checkConversionLint(t *testing.T, root string, want []string) {
	t.Helper()

	expected := make([]finding, len(want))
	for i, span := range want {
		expected[i] = finding{span, `"` + galleryTypo + `". Did you mean "omitted"?`}
	}

	checkFindings(t, root, conversionRule, "warning", "The declared object type", expected)
}

func enableConversions(t *testing.T, root, settings string) {
	t.Helper()

	path := filepath.Join(root, ".tflint.hcl")
	write(t, path, append(read(t, path), []byte(`
rule "provider_schema_discarded_object_attribute" { enabled = false }
rule "provider_schema_discarded_typed_object_attribute" {
  enabled = true
  `+settings+`
}
`)...))
}
