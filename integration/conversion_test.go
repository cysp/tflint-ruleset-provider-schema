//go:build integration

package integration_test

import (
	"net/url"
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
		"conversions/callers.tf:8,14-24",
		"conversions/callers.tf:14,14-24",
		"conversions/callers.tf:20,24-34",
		"conversions/inputs.auto.tfvars.json:1,28-38",
		"conversions/imports.tf:8,22-32",
		"conversions/main.tf:3,15-23",
		"conversions/main.tf:8,81-89",
		"conversions/main.tf:30,52-58",
		"conversions/main.tf:36,14-24",
		"conversions/main.tf:47,14-22",
		"conversions/main.tf:51,27-35",
		"conversions/overrides.tf:3,15-23",
		"conversions/overrides.tf:21,72-80",
		"conversions/repetition.tf:4,19-27",
		"conversions/override.tf:19,15-23",
		"conversions/settings.tf.json:5,20-30",
		"conversions/settings.tf.json:17,16-102",
		"conversions/settings.tf.json:20,16-101",
		"conversions/settings.tf.json:27,25-52",
		"conversions/staging.tfvars:1,24-32",
		"conversions/terraform.tfvars:1,24-32",
	}

	t.Run("authored default with supplied input", func(t *testing.T) {
		t.Setenv("TF_VAR_options", `{"omitted":true}`)
		checkConversionLint(t, root, want)
	})

	for _, corrected := range []bool{false, true} {
		if corrected {
			for _, file := range []string{"main.tf", "callers.tf", "imports.tf", "overrides.tf", "override.tf", "repetition.tf", "settings.tf.json", "inputs.auto.tfvars.json", "terraform.tfvars", "staging.tfvars"} {
				path := filepath.Join(root, file)
				write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), galleryTypo, "omitted")))
			}

			want = nil
		}

		checkConversionLint(t, root, want)
		plan := terraformPlan(t, root)
		checkOutput(t, plan, "results", map[string]any{
			"variable": corrected, "optional": corrected, "assigned": corrected, "child": corrected, "loop": corrected,
			"map_key": true, "missing": false,
		})
		checkOutput(t, plan, "typed", []any{map[string]any{"omitted": corrected}})
		checkOutput(t, plan, "inline", corrected)
		checkOutput(t, plan, "json_expression", corrected)
		checkOutput(t, plan, "json_reference", corrected)
		checkOutput(t, plan, "widened", map[string]any{"omitted": corrected})
		checkOutput(t, plan, "widened_nested", corrected)
		checkOutput(t, plan, "overridden", false)
		checkOutput(t, plan, "counts", []any{corrected, corrected})
		instances := []any{corrected, true}
		checkOutput(t, plan, "callers", []any{instances, instances, instances, instances})
	}

	t.Run("JSON local reads the supplied input", func(t *testing.T) {
		t.Setenv("TF_VAR_json_options", `{"`+galleryTypo+`":true}`)
		checkConversionLint(t, root, []string{"conversions/settings.tf.json:20,16-101"})
		checkOutput(t, terraformPlan(t, root), "json_reference", false)
	})

	// The projection is reportable without a spelling hint when the caller
	// removes its local suppression.
	calls := filepath.Join(root, "callers.tf")
	write(t, calls, []byte(strings.Replace(string(read(t, calls)), "tflint-ignore: ", "intentionally project: ", 1)))
	checkFindings(t, root, conversionRule, "warning", "The declared object type", []finding{
		{"conversions/callers.tf:26,15-29", `"tracking_label".`},
	})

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

// Exercise an installed module using an offline package source supported by terraform init.
func testInstalledInput(t *testing.T) {
	t.Helper()
	root := fixture(t, "conversions")
	// Use an isolated caller containing one call to a package outside the root.
	caller := filepath.Join(filepath.Dir(root), "caller")

	err := os.Mkdir(caller, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(caller, ".tflint.hcl"), read(t, filepath.Join(root, ".tflint.hcl")))
	enableConversions(t, caller, "")
	path := filepath.Join(caller, "main.tf")
	packageDir := filepath.ToSlash(filepath.Join(root, "child"))
	packageURL := (&url.URL{Scheme: "file", Path: packageDir}).String()
	source := `module "installed" {
  source  = "` + packageURL + `"
  options = { ` + galleryTypo + ` = true }
}
output "omitted" { value = module.installed.omitted }
`
	// Absolute paths are also installed packages. Before init the caller
	// has no installed target against which to check its argument.
	write(t, path, []byte(strings.Replace(source, packageURL, packageDir, 1)))
	checkConversionLint(t, caller, nil)
	run(t, caller, 0, "terraform", "init", "-backend=false", "-input=false")
	checkConversionLint(t, caller, []string{"caller/main.tf:3,15-23"})
	write(t, path, []byte(source))
	checkConversionLint(t, caller, []string{"caller/main.tf:3,15-23"})
	checkOutput(t, terraformPlan(t, caller), "omitted", false)
	write(t, path, []byte(strings.ReplaceAll(source, galleryTypo, "omitted")))
	checkConversionLint(t, caller, nil)
	checkOutput(t, terraformPlan(t, caller), "omitted", true)
}

func testEscapedConversion(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("conversions", "escape"))
	enableConversions(t, root, "")
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false")

	for _, variant := range []struct{ file, source string }{
		{"override.tf", "resource \"terraform_data\" \"escaped\" {\n  _ { triggers_replace = \"test\" }\n}"},
		{"override.tf.json", `{"resource":{"terraform_data":{"escaped":{"_":{"triggers_replace":"test"}}}}}`},
	} {
		path := filepath.Join(root, variant.file)
		write(t, path, []byte(variant.source))
		checkOutput(t, terraformPlan(t, root), "instances", map[string]any{"first": true, "second": false})
		checkConversionLint(t, root, []string{"escape/main.tf:4,21-31"})

		err := os.Remove(path)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func testModuleEscape(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("conversions", "module_escape"))
	enableConversions(t, root, "")
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false")

	want := []string{
		"module_escape/main.tf:4,25-33",
		"module_escape/main.tf:23,14-50",
		"module_escape/main.tf:37,17-39",
		"module_escape/main.tf.json:5,25-103",
		"module_escape/main.tf.json:9,18-96",
	}
	checkConversionLint(t, root, want)
	checkOutput(t, terraformPlan(t, root), "values", []any{false, false, false, true, false, false})

	// Terraform applies the override before expansion. TFLint can instead
	// visit the invalid index in the unused primary escape block.
	mainFile := filepath.Join(root, "main.tf")
	write(t, mainFile, []byte(strings.Replace(string(read(t, mainFile)), "[{}][count.index]", "[{}][count.index + 1]", 1)))
	checkConversionLint(t, root, want)

	for _, name := range []string{"main.tf", "main.tf.json"} {
		path := filepath.Join(root, name)
		write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), galleryTypo, "omitted")))
	}

	checkConversionLint(t, root, nil)
	checkOutput(t, terraformPlan(t, root), "values", []any{true, true, true, true, true, true})
}

func testModuleSourceSpellings(t *testing.T) {
	t.Helper()
	root := fixture(t, "conversions")
	// Install the same package using two Terraform source notations. Git
	// resolves the test repository locally and permits only the file protocol.
	sourceDir := filepath.Join(root, "child")
	run(t, sourceDir, 0, "git", "init", "--initial-branch=main")
	run(t, sourceDir, 0, "git", "add", "main.tf")
	run(t, sourceDir, 0, "git", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-m", "fixture")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url."+(&url.URL{Scheme: "file", Path: filepath.ToSlash(sourceDir)}).String()+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://github.com/ruleset-fixture/example.git")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")

	caller := filepath.Join(filepath.Dir(root), "caller")

	err := os.Mkdir(caller, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(caller, ".tflint.hcl"), read(t, filepath.Join(root, ".tflint.hcl")))
	enableConversions(t, caller, "")
	path := filepath.Join(caller, "main.tf")

	const short = "github.com/ruleset-fixture/example?ref=main"

	source := `module "short" {
  source  = "` + short + `"
  options = { ` + galleryTypo + ` = true }
}
module "canonical" {
  source  = "git::https://github.com/ruleset-fixture/example.git?ref=main"
  options = { ` + galleryTypo + ` = true }
}
module "relative" {
  source  = "..\\conversions\\child"
  options = { ` + galleryTypo + ` = true }
}
output "flags" { value = [module.short.omitted, module.canonical.omitted, module.relative.omitted] }
`
	write(t, path, []byte(source))
	run(t, caller, 0, "terraform", "init", "-backend=false", "-input=false")
	checkOutput(t, terraformPlan(t, caller), "flags", []any{false, false, false})
	checkConversionLint(t, caller, []string{"caller/main.tf:3,15-23", "caller/main.tf:7,15-23", "caller/main.tf:11,15-23"})
	write(t, path, []byte(strings.ReplaceAll(source, galleryTypo, "omitted")))
	checkConversionLint(t, caller, nil)
	checkOutput(t, terraformPlan(t, caller), "flags", []any{true, true, true})
	// Keep the first installation on disk while changing its requested ref.
	write(t, path, []byte(strings.Replace(source, short, strings.Replace(short, "ref=main", "ref=changed", 1), 1)))
	checkConversionLint(t, caller, []string{"caller/main.tf:7,15-23", "caller/main.tf:11,15-23"})
}
