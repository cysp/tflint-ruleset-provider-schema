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
	"strconv"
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

	t.Run("typed conversions", testConversions)
	t.Run("normalized iterator", testNormalizedIterator)
	t.Run("inline reachability", testInlineReachability)
	t.Run("staged defaults", testStagedDefaults)
	t.Run("installed module conversion", testInstalledInput)
	t.Run("module source spellings", testModuleSourceSpellings)
	t.Run("escaped conversion", testEscapedConversion)
	t.Run("conversion failures", testConversionFailures)
	t.Run("try fallback", testTryFallback)
	t.Run("collection projections", testCollectionProjections)
	t.Run("shared fallbacks", testSharedFallbacks)
	t.Run("complementary filters", testComplementaryFilters)
	t.Run("filter locals", testFilterLocals)
	t.Run("string sets", testStringSets)
	t.Run("finite set expressions", testFiniteSetExpressions)
	t.Run("deferred collections", testDeferredCollections)
	t.Run("folded guards", testFoldedGuards)
	t.Run("recovered children", testRecoveredChildren)
	t.Run("recovered repetition", testRecoveredRepetition)
	t.Run("recovered siblings", testRecoveredSiblings)
	t.Run("reversed sets", testReversedSets)
	t.Run("nullable choices", testNullableChoices)
	t.Run("required elements", testRequiredElements)
	t.Run("protected length", testProtectedLength)
	t.Run("protected composition", testProtectedComposition)
	t.Run("prefix conversion", testPrefixConversion)
	t.Run("singleton selection", testSingletonSelection)
	t.Run("protected provider", testProtectedProvider)
	t.Run("protected try results", testTryResults)
	t.Run("provider iterator values", testProviderIteratorValues)
	t.Run("module", testModule)
	t.Run("uninitialized", testUninitialized)
	t.Run("census", testCensus)
	t.Run("map key identity", testMapKeyIdentity)
	t.Run("contentful", testContentful)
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
		{"module/expressions.tf:28,5-31", `"selection_extra".`},
		{"module/expressions.tf:29,29-52", `"selection_extra".`},
		{"module/expressions.tf:30,11-25", `"selection_extra".`},
		{"module/expressions.tf:32,5-31", `"common_extra".`},
		{"module/expressions.tf:33,5-78", `"common_extra".`},
		{"module/expressions.tf:42,13-28", `"generated_extra".`},
		{"module/expressions.tf:46,13-53", `"decoded_extra".`},
		{"module/expressions.tf:53,7-18", `"public_name".`},
		{"module/expressions.tf:59,15-25", `"selection_extra".`},
		{"module/expressions.tf:64,14-65", `"selection_extra".`},
		{"module/expressions.tf:87,39-53", `"generated_block_extra".`},
		{"module/expressions.tf:94,34-52", `"legacy_block_extra".`},
		{"module/expressions.tf:100,14-36", `"instance_extra".`},
		{"module/expressions.tf:105,14-65", `"selection_extra".`},
		{"module/expressions.tf:121,14-36", `"public_common".`},
		{"module/expressions.tf:133,36-52", `"public_iteration".`},
		{"module/expressions.tf:140,57-71", `"public_dynamic".`},
		{"module/expressions.tf:153,5-110", `"shared".`},
		{"module/expressions.tf:177,13-36", `"public_extra".`},
		{"module/expressions.tf:195,16-39", `"copy_0".`},
		{"module/expressions.tf:195,16-39", `"copy_1".`},
		{"module/expressions.tf:204,14-106", `"common_extra".`},
		{"module/json.tf.json:21,20-106", `"json_extra".`},
		{"module/json.tf.json:24,21-131", `"shared".`},
		{"module/json.tf.json:6,11-26", `"surplus".`},
		{"module/json.tf.json:7,32-39", `"feild".`},
		{"module/json.tf.json:8,11-60", `"extra".`},
		{"module/json.tf.json:9,11-39", `"composed".`},
		{"module/json.tf.json:10,11-40", `"decomposed".`},
		{"module/json.tf.json:11,11-44", `"selection_extra".`},
		{"module/json.tf.json:12,11-42", `"common_extra".`},
		{"module/json.tf.json:18,20-47", `"json_instance_extra".`},
		{"module/main.tf:19,5-13", `"surplus".`},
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

	t.Run("selector", func(t *testing.T) {
		dir := fixture(t, "selection")
		write(t, filepath.Join(dir, "schema.json"), read(t, filepath.Join(root, "schema.json")))
		testSelector(t, dir)
	})

	t.Run("dynamic iterator scope", func(t *testing.T) {
		dir := fixture(t, "iterator-scope")
		write(t, filepath.Join(dir, "schema.json"), read(t, filepath.Join(root, "schema.json")))
		testIteratorScope(t, dir)
	})

	t.Run("dynamic block input", func(t *testing.T) {
		dir := fixture(t, "iteration")
		write(t, filepath.Join(dir, "schema.json"), read(t, filepath.Join(root, "schema.json")))

		testIteration(t, dir)
	})
}

func testSelector(t *testing.T, root string) {
	t.Helper()

	path := filepath.Join(root, "main.tf")
	source := string(read(t, path))
	generated := []finding{
		{"selection/generated.tf:3,5-9", `"filed". Did you mean "field"?`},
		{"selection/generated.tf.json:5,20-138", `"filed". Did you mean "field"?`},
		{"selection/generated.tf:15,14-31", `"filed". Did you mean "field"?`},
	}

	for _, mark := range []string{"sensitive", "ephemeral", "public"} {
		t.Run(mark, func(t *testing.T) {
			setting := mark + " = true"
			if mark == "public" {
				setting = "sensitive = false"
			}

			write(t, path, []byte(strings.Replace(source, "sensitive = true", setting, 1)))

			for _, input := range []string{"1", "other"} {
				t.Run(input, func(t *testing.T) {
					t.Setenv("TF_VAR_selector", input)

					want := []finding{{"selection/main.tf:12,5-112", `"shared".`}}

					if mark == "public" {
						span := "selection/main.tf:12,21-66"
						branch := `"numeric_only".`
						choice := `"first_choice".`

						if input == "other" {
							span = "selection/main.tf:12,69-112"
							branch = `"other_only".`
							choice = `"second_choice".`
						}

						want = []finding{
							{span, `"shared".`},
							{span, branch},
							{"selection/shadow.tf:11,54-78", choice},
							{"selection/shadow.tf:16,56-81", choice},
						}

						if input == "1" {
							want = append(want, finding{"selection/main.tf:18,16-26", `"count_only".`})
							want = append(want, finding{"selection/generated.tf:15,35-53", `"numeric_title".`})
						} else {
							want = append(want, finding{"selection/generated.tf:15,35-53", `"other_title".`})
						}
					}

					checkLint(t, root, slices.Concat(generated, want))
				})
			}
		})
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
				fix := strings.NewReplacer("is_secert", "is_secret", "is_secrt", "is_secret", "-2 = true", "is_secret = true")

				for _, name := range []string{"override.tf", "main.tf.json", "main.tf", "iteration.tf"} {
					path := filepath.Join(root, name)
					write(t, path, []byte(fix.Replace(string(read(t, path)))))
				}
			}

			plan := terraformPlan(t, root)
			checkOutput(t, plan, "iterated_secrets", map[string]any{"direct": corrected, "shared": corrected})

			header := map[string]any{"value": "placeholder", "is_secret": corrected}
			want := map[string]any{
				"native":     header,
				"shared":     map[string]any{"value": "merged", "is_secret": corrected},
				"numeric":    map[string]any{"value": "numeric", "is_secret": corrected},
				"json":       header,
				"dynamic":    map[string]any{"value": "dynamic", "is_secret": true},
				"projection": map[string]any{"value": "projected", "is_secret": false},
			}

			if plan.PlannedValues.Outputs["headers"] == nil {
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
					finding{"census/iteration.tf:19,37-54", `"is_secert". Did you mean "is_secret"?`},
					finding{"census/iteration.tf:19,37-54", `"is_secrt". Did you mean "is_secret"?`},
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

func testMapKeyIdentity(t *testing.T) {
	root := fixture(t, "identity")
	initWithProviderLock(t, root, "census")

	path := filepath.Join(root, "main.tf")
	source := string(read(t, path))

	for _, keys := range []string{"deferred", "same", "distinct"} {
		t.Run(keys, func(t *testing.T) {
			config := source
			wantHeaders := map[string]any{"last": map[string]any{"value": "effective", "is_secret": true}}

			var want []finding

			if keys != "deferred" {
				config = strings.Replace(config, "uuid()", `"last"`, 1)
			}

			if keys == "distinct" {
				config = strings.Replace(config, "(local.header_key)", `"first"`, 1)
				wantHeaders["first"] = map[string]any{"value": "overwritten", "is_secret": false}
				want = []finding{{"identity/main.tf:28,22-35", `"is_secert". Did you mean "is_secret"?`}}
			}

			write(t, path, []byte(config))

			plan := terraformPlan(t, root)
			output := plan.OutputChanges["merged_headers"]

			switch {
			case output == nil:
				t.Fatal("Terraform plan is missing the merged headers")
			case keys == "deferred":
				if output.AfterUnknown != true {
					t.Errorf("planned merged headers after_unknown = %#v, want true", output.AfterUnknown)
				}

				// Console resolves the shared UUID in one evaluation, so we can
				// check which header survives even though the plan defers its key.
				expr := `one(values(local.headers)) == { value = "effective", is_secret = true }`
				if got := string(runWithInput(t, root, expr+"\n", 0, "terraform", "console")); strings.TrimSpace(got) != "true" {
					t.Errorf("effective merged header did not match: %s", got)
				}
			case !reflect.DeepEqual(output.After, wantHeaders):
				t.Errorf("planned merged headers = %#v, want %#v", output.After, wantHeaders)
			}

			checkLint(t, root, want)
		})
	}
}

//nolint:misspell // The fixture reproduces the field typo from chikachow/infrastructure#78.
func testContentful(t *testing.T) {
	root := fixture(t, "contentful")
	run(t, root, 0, "terraform", "init", "-input=false", "-backend=false")

	mainPath := filepath.Join(root, "main.tf")
	mainSource := string(read(t, mainPath))
	generatedPath := filepath.Join(root, "generated.tf")
	generatedSource := string(read(t, generatedPath))

	for _, variant := range []struct {
		name, filter                   string
		internalFields, externalFields int
	}{
		{"no filter", "", 2, 2},
		{"public filter", " if var.enabled", 2, 2},
		{"iterator filter", " if length(id) > 5", 1, 1},
		{"excluded", " if var.enabled", 0, 0},
		{"protected filter", ` if var.audience == "internal"`, 2, 0},
		{"public value", "", 2, 2},
		{"corrected", " if var.enabled", 2, 2},
	} {
		t.Run(variant.name, func(t *testing.T) {
			corrected := variant.name == "corrected"
			mainConfig := mainSource
			generated := strings.ReplaceAll(generatedSource, " if var.enabled", variant.filter)

			var want []finding

			if corrected {
				mainConfig = strings.ReplaceAll(mainConfig, "ommitted", "omitted")
				generated = strings.ReplaceAll(generated, "ommitted", "omitted")
			} else {
				const typo = `"ommitted". Did you mean "omitted"?`

				want = append(want, finding{"contentful/main.tf:38,27-50", typo})
				if variant.internalFields > 0 && variant.externalFields > 0 {
					want = append(want,
						finding{"contentful/generated.tf:20,5-13", typo},
						finding{"contentful/generated.tf:43,5-13", typo},
					)
				}
			}

			if variant.name == "public value" {
				generated = strings.Replace(generated, "sensitive = true", "sensitive = false", 1)
			}

			t.Setenv("TF_VAR_enabled", strconv.FormatBool(variant.name != "excluded"))
			write(t, mainPath, []byte(mainConfig))
			write(t, generatedPath, []byte(generated))

			for _, audience := range []string{"internal", "external"} {
				t.Run(audience, func(t *testing.T) {
					t.Setenv("TF_VAR_audience", audience)

					count := variant.externalFields
					if audience == "internal" {
						count = variant.internalFields
					}

					omitted := slices.Repeat([]any{corrected && audience == "internal"}, count)
					plan := terraformPlan(t, root)
					checkOutput(t, plan, "generated_omitted", map[string]any{"literal": omitted, "merged": omitted})
					checkOutput(t, plan, "subtitle_omitted", corrected)
					checkLint(t, root, want)
				})
			}
		})
	}

	t.Run("nested merge", func(t *testing.T) {
		write(t, mainPath, []byte(strings.ReplaceAll(mainSource, "ommitted", "omitted")))
		write(t, generatedPath, []byte(strings.ReplaceAll(generatedSource, "ommitted", "omitted")))
		testGeneratedItems(t, root)
	})
}

func testGeneratedItems(t *testing.T, root string) {
	t.Helper()

	path := filepath.Join(root, "items.tf")
	source := string(read(t, path))

	for _, winner := range []string{"correct", "misspelled"} {
		t.Run(winner+" last", func(t *testing.T) {
			typo := winner == "misspelled"
			config := source

			var want []finding

			if typo {
				config = strings.Replace(source, "local.misspelled, local.correct", "local.correct, local.misspelled", 1)
				want = []finding{{"contentful/items.tf:22,21-39", `"validatons". Did you mean "validations"?`}}
			}

			write(t, path, []byte(config))

			for _, audience := range []string{"internal", "external"} {
				t.Run(audience, func(t *testing.T) {
					t.Setenv("TF_VAR_audience", audience)

					// The provider drops the typo, so both orders plan empty validations.
					// Also check the keys of the object before conversion to establish the winner.
					checkOutput(t, terraformPlan(t, root), "array_items", map[string]any{
						"authored_typo": typo, "planned_validations": []any{},
					})
					checkLint(t, root, want)
				})
			}
		})
	}
}

func checkOutput(t *testing.T, plan tfjson.Plan, name string, want any) {
	t.Helper()

	output := plan.PlannedValues.Outputs[name]
	if output == nil || !reflect.DeepEqual(output.Value, want) {
		t.Errorf("planned %s = %+v, want %#v", name, output, want)
	}
}

func terraformPlan(t *testing.T, root string) tfjson.Plan {
	t.Helper()
	run(t, root, 0, "terraform", "validate")
	run(t, root, 0, "terraform", "plan", "-input=false", "-refresh=false", "-out=example.plan")

	var plan tfjson.Plan

	err := json.Unmarshal(run(t, root, 0, "terraform", "show", "-json", "example.plan"), &plan)
	if err != nil {
		t.Fatal(err)
	}

	if plan.PlannedValues == nil {
		t.Fatal("Terraform plan is missing the planned values")
	}

	return plan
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
	checkFindings(t, root, "provider_schema_discarded_object_attribute", "error", "The provider's object type", want)
}

func checkFindings(t *testing.T, root, rule, severity, subject string, want []finding) {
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
		if issue.Rule.Name != rule || issue.Rule.Severity != severity {
			t.Errorf("unexpected rule: %+v", issue.Rule)
		}

		span := filepath.ToSlash(issue.Range.String())

		index := slices.IndexFunc(remaining, func(expected finding) bool {
			return span == expected.span && issue.Message == subject+" has no attribute "+expected.suffix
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

func initWithProviderLock(t *testing.T, root, lockFixture string, flags ...string) {
	t.Helper()

	const lock = ".terraform.lock.hcl"

	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", lockFixture, lock)))

	args := append([]string{"init", "-backend=false", "-input=false"}, flags...)
	run(t, root, 0, "terraform", args...)
}

func run(t *testing.T, dir string, code int, tool string, args ...string) []byte {
	t.Helper()

	return runWithInput(t, dir, "", code, tool, args...)
}

func runWithInput(t *testing.T, dir, input string, code int, tool string, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), tool, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)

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
