//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
)

//nolint:paralleltest // The module fixture overrides PATH for its Terraform executable.
func TestPlugin(t *testing.T) {
	bin := t.TempDir()

	plugin := "tflint-ruleset-provider-schema"
	if runtime.GOOS == "windows" {
		plugin += ".exe"
	}

	run(t, "..", 0, "go", "build", "-o", filepath.Join(bin, plugin), ".")
	t.Setenv("TFLINT_PLUGIN_DIR", bin)
	t.Setenv("TF_DATA_DIR", ".terraform")

	t.Run("module", testModule)
	t.Run("uninitialized", testUninitialized)
	t.Run("census", testCensus)
}

func testModule(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("schema command fixture uses a POSIX shell")
	}

	root := fixture(t, "module")
	t.Setenv("PATH", filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("TF_WORKSPACE", "blue")

	child := filepath.Join(root, "child")
	for _, name := range []string{"schema.json", ".tflint.hcl"} {
		write(t, filepath.Join(child, name), read(t, filepath.Join(root, name)))
	}

	checkLint(t, root, []finding{
		{"module/json.tf.json:6,11-26", `"surplus".`},
		{"module/json.tf.json:7,32-39", `"feild".`},
		{"module/json.tf.json:8,11-60", `"extra".`},
		{"module/json.tf.json:9,11-39", `"composed".`},
		{"module/json.tf.json:10,11-40", `"decomposed".`},
		{"module/main.tf:20,8-18", `"surplus".`},
		{"module/main.tf:21,25-30", `"feild".`},
		{"module/main.tf:26,38-49", `"other-key".`},
		{"module/main.tf:33,39-47", `"alternat". Did you mean "alternate"?`},
		{"module/main.tf:33,56-62", `"enabld".`},
		{"module/main.tf:33,72-79", `"enabeld".`},
		{"module/main.tf:37,18-23", `"feild". Did you mean "field"?`},
		{"module/main.tf:79,16-22", `"enabld". Did you mean "enabled"?`},
		{"module/main.tf:104,13-32", `"extra".`},
		{"module/main.tf:108,20-30", `"surplus".`},
		{"module/main.tf:108,34-39", `"extra".`},
	})
	checkLint(t, child, []finding{{"child/main.tf:2,16-21", `"filed". Did you mean "field"?`}})

	for _, dir := range []string{root, child} {
		if calls := string(read(t, filepath.Join(dir, "calls"))); calls != "blue: providers schema -json -no-color\n" {
			t.Errorf("schema workspace and command in %s: %q", dir, calls)
		}
	}
}

func testUninitialized(t *testing.T) {
	t.Setenv("TF_IN_AUTOMATION", "")
	root := fixture(t, "census")

	report := lint(t, root, 1)
	if len(report.Issues) != 0 || len(report.Errors) != 1 {
		t.Fatalf("unexpected TFLint report: %+v", report)
	}

	message := report.Errors[0].Message
	if !strings.Contains(message, "terraform providers schema") || !strings.Contains(message, "terraform init") {
		t.Errorf("missing schema command or initialization guidance in %q", message)
	}

	if strings.ContainsRune(message, '\x1b') {
		t.Errorf("schema error contains terminal escapes: %q", message)
	}
}

func testCensus(t *testing.T) {
	root := fixture(t, "census")
	run(t, root, 0, "terraform", "init", "-input=false", "-backend=false")

	for _, name := range []string{"typo", "corrected"} {
		t.Run(name, func(t *testing.T) {
			corrected := name == "corrected"
			if corrected {
				fix := strings.NewReplacer("is_secert", "is_secret", "-2 = true", "is_secret = true")

				for _, name := range []string{"override.tf", "main.tf.json", "main.tf"} {
					path := filepath.Join(root, name)
					write(t, path, []byte(fix.Replace(string(read(t, path)))))
				}
			}

			run(t, root, 0, "terraform", "validate")
			run(t, root, 0, "terraform", "plan", "-input=false", "-refresh=false", "-out=example.plan")

			var plan tfjson.Plan

			err := json.Unmarshal(run(t, root, 0, "terraform", "show", "-json", "example.plan"), &plan)
			if err != nil {
				t.Fatal(err)
			}

			header := map[string]any{"value": "placeholder", "is_secret": corrected}
			want := map[string]any{
				"native":     header,
				"shared":     map[string]any{"value": "merged", "is_secret": corrected},
				"numeric":    map[string]any{"value": "numeric", "is_secret": corrected},
				"json":       header,
				"dynamic":    map[string]any{"value": "dynamic", "is_secret": true},
				"projection": map[string]any{"value": "projected", "is_secret": false},
			}

			if plan.PlannedValues == nil || plan.PlannedValues.Outputs["headers"] == nil {
				t.Fatal("Terraform plan is missing the headers output")
			}

			if got := plan.PlannedValues.Outputs["headers"].Value; !reflect.DeepEqual(got, want) {
				t.Fatalf("planned headers = %#v, want %#v", got, want)
			}

			findings := []finding{
				{"census/main.tf.json:23,29-44", `"extra".`},
				{"census/main.tf.json:23,29-44", `"metadata".`},
			}
			if !corrected {
				findings = append(findings,
					finding{"census/override.tf:10,11-20", `"is_secert". Did you mean "is_secret"?`},
					finding{"census/override.tf:12,24-36", `"is_secert". Did you mean "is_secret"?`},
					finding{"census/override.tf:15,42-44", `"-2".`},
					finding{"census/main.tf.json:20,15-26", `"is_secert". Did you mean "is_secret"?`},
				)
			}

			checkLint(t, root, findings)

			if corrected {
				t.Run("without projection exception", func(t *testing.T) {
					path := filepath.Join(root, "override.tf")
					write(t, path, bytes.Replace(read(t, path), []byte("# tflint-ignore:"), []byte("#"), 1))

					checkLint(t, root, append(findings,
						finding{"census/override.tf:14,27-37", `"extra".`},
						finding{"census/override.tf:14,27-37", `"metadata".`},
					))
				})
			}
		})
	}
}

type lintReport struct {
	Issues []struct {
		Range hcl.Range `json:"range"`
		Rule  struct {
			Name     string `json:"name"`
			Severity string `json:"severity"`
		} `json:"rule"`
		Message string `json:"message"`
	} `json:"issues"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func lint(t *testing.T, root string, code int) lintReport {
	t.Helper()
	out := run(t, filepath.Dir(root), code, "tflint", "--chdir="+filepath.Base(root), "--format=json", "--no-color", "--call-module-type=local")

	var report lintReport

	err := json.Unmarshal(out, &report)
	if err != nil {
		t.Fatal(err)
	}

	return report
}

type finding struct{ span, suffix string }

func checkLint(t *testing.T, root string, want []finding) {
	t.Helper()

	code := 0
	if len(want) > 0 {
		code = 2
	}

	report := lint(t, root, code)
	if len(report.Errors) > 0 {
		t.Fatalf("TFLint errors: %+v", report.Errors)
	}

	remaining := slices.Clone(want)

	for _, issue := range report.Issues {
		if issue.Rule.Name != "provider_schema_discarded_object_attribute" || issue.Rule.Severity != "error" {
			t.Errorf("unexpected rule: %+v", issue.Rule)
		}

		span := filepath.ToSlash(issue.Range.String())

		index := slices.IndexFunc(remaining, func(expected finding) bool {
			return span == expected.span && issue.Message == "The provider's object type has no attribute "+expected.suffix
		})
		if index == -1 {
			t.Errorf("unexpected issue %s: %s", span, issue.Message)

			continue
		}

		remaining = slices.Delete(remaining, index, index+1)
	}

	if len(remaining) > 0 {
		t.Errorf("missing findings: %v", remaining)
	}
}

func fixture(t *testing.T, name string) string {
	t.Helper()

	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(parent, name)

	err = os.CopyFS(root, os.DirFS(filepath.Join("..", "testdata", name)))
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(root, ".tflint.hcl"), []byte("plugin \"provider-schema\" { enabled = true }\nplugin \"terraform\" { enabled = false }\n"))

	return root
}

func run(t *testing.T, dir string, code int, tool string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), tool, args...)
	cmd.Dir = dir

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("%v: %v (want exit %d)\n%s%s", cmd.Args, err, code, out, &stderr)
	}

	return out
}

func read(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()

	err := os.WriteFile(path, data, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}
