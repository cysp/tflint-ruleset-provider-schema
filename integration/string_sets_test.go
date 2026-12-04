//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testStringSets(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "string_sets"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)
	path := filepath.Join(root, "main.tf")
	source := string(read(t, path))

	for _, repair := range []struct {
		name              string
		disabled, omitted bool
	}{
		{"original", false, false},
		{"repair disabled", true, false},
		{"repair omitted", false, true},
		{"repair both", true, true},
	} {
		text := source
		if repair.disabled {
			text = strings.ReplaceAll(text, statusTypo, "disabled")
		}

		if repair.omitted {
			text = strings.ReplaceAll(text, galleryTypo, "omitted")
		}

		write(t, path, []byte(text))

		bindings := []stringSetBinding{{"unset", "", false}, {"false", "null", false}, {"true", `"bold"`, false}}
		if !repair.disabled && !repair.omitted {
			bindings = append(bindings, stringSetBinding{"unset", "", true}, stringSetBinding{"false", `""`, true}, stringSetBinding{"true", `"plain"`, true})
		}

		for _, binding := range bindings {
			t.Run(repair.name+"/"+binding.pick+"/hidden="+strconv.FormatBool(binding.hidden), func(t *testing.T) {
				vars := ""

				if binding.pick != "unset" {
					t.Setenv("TF_VAR_pick", binding.pick)
					vars = "extra_mark = " + binding.mark + "\n"
				}

				write(t, filepath.Join(root, "mark.auto.tfvars"), []byte(vars))
				t.Setenv("TF_VAR_hidden", strconv.FormatBool(binding.hidden))
				managedWant, declaredWant := stringSetFindings(binding, repair.disabled, repair.omitted)

				write(t, config, provider)
				t.Run("provider", func(t *testing.T) { checkLint(t, root, managedWant) })
				write(t, config, declared)
				t.Run("declared", func(t *testing.T) {
					checkFindings(t, root, conversionRule, "warning", "The declared object type", declaredWant)
				})

				if binding.pick != "unset" {
					checkStringSetPlan(t, terraformPlan(t, root), binding, repair.disabled, repair.omitted)
				}
			})
		}
	}
}

type stringSetBinding struct {
	pick, mark string // mark is an HCL literal so null differs from the string "null".
	hidden     bool
}

func stringSetFindings(binding stringSetBinding, disabled, omitted bool) ([]finding, []finding) {
	const (
		path     = "string_sets/main.tf:"
		guards   = "string_sets/comparisons.tf:"
		required = `"` + statusTypo + `". Did you mean "disabled"?`
		optional = `"` + galleryTypo + `". Did you mean "omitted"?`
		first    = path + "86,11-52"
		numbers  = path + "126,11-34"
	)

	var managed, declared []finding

	for _, use := range []struct{ resource, output string }{
		{"46,21-37", "51,11-27"}, // union
		{"61,21-44", "66,11-34"}, // intersection
		{"76,21-43", "81,11-33"}, // subtraction
	} {
		if !disabled {
			managed = append(managed, finding{path + use.resource, required})
			declared = append(declared, finding{path + use.output, required})
		}

		if binding.pick == "true" && !omitted {
			managed = append(managed, finding{path + use.resource, optional})
			declared = append(declared, finding{path + use.output, optional})
		}
	}

	if !disabled {
		managed = append(managed, finding{guards + "20,21-34", required})
		declared = append(declared,
			finding{guards + "27,11-24", required}, // string equality
			finding{guards + "32,11-24", required}, // tostring(bool) equality
			finding{path + "91,11-27", required},   // direct selection
			finding{numbers, required},
			finding{path + "145,11-93", required}, // mandatory sorted prefix
		)

		if binding.pick == "false" {
			declared = append(declared,
				finding{first, required},
				finding{path + "111,117-132", required}, // non-null set
				finding{path + "112,127-142", required}, // successful eager operand
			)
		}
	}

	if binding.pick == "true" && !omitted {
		declared = append(declared, finding{first, optional}, finding{numbers, optional})
	}

	if !disabled && binding.mark != "" && binding.mark != `""` {
		declared = append(declared, finding{guards + "44,83-97", required}) // null short-circuits length

		if binding.mark != "null" {
			declared = append(declared, finding{guards + "43,26-101", required}) // caught comparison succeeds
		}
	}

	return managed, declared
}

func checkStringSetPlan(t *testing.T, plan tfjson.Plan, binding stringSetBinding, disabled, omitted bool) {
	t.Helper()

	field := func(id string, disabled, omitted bool) map[string]any {
		return map[string]any{"id": id, "name": "Field", "type": "Symbol", "required": false, "localized": false, "disabled": disabled, "omitted": omitted}
	}
	mandatory := field("m", disabled, false)
	safe := field("safe", false, false)
	rows := []any{mandatory}
	flags := []any{[]any{"m", strconv.FormatBool(disabled), "false"}}

	if binding.pick == "true" {
		rows = append([]any{field("a", false, omitted)}, rows...)
		flags = append([]any{[]any{"a", "false", strconv.FormatBool(omitted)}}, flags...)
	}

	for _, name := range []string{"union", "intersection", "subtraction"} {
		checkOutput(t, plan, name, rows)
	}

	checkOutput(t, plan, "managed", map[string]any{"union": flags, "intersection": flags, "subtraction": flags})
	checkOutput(t, plan, "first", rows[0])
	checkOutput(t, plan, "direct", mandatory)
	checkOutput(t, plan, "stable_first", mandatory)
	checkOutput(t, plan, "empty_numbers", rows)
	checkOutput(t, plan, "empty_objects", false)
	checkOutput(t, plan, "coerced", []any{safe})
	checkOutput(t, plan, "caught", map[string]any{"null_set": binding.pick == "false", "eager": binding.pick == "false"})

	protected := []any{safe}
	if !binding.hidden {
		protected = []any{mandatory, safe}
	}

	checkOutput(t, plan, "protected", protected)

	byMark, byBool, private := []any{mandatory}, []any{mandatory}, []any{safe}
	markFlags := []any{disabled}

	if binding.mark == `"bold"` {
		byMark = []any{safe, mandatory}
		markFlags = []any{false, disabled}
		private = []any{safe, mandatory}
	}

	if binding.pick == "true" {
		byBool = []any{safe, mandatory}
	}

	checkOutput(t, plan, "by_mark", byMark)
	checkOutput(t, plan, "by_bool", byBool)
	checkOutput(t, plan, "mark_flags", markFlags)
	checkOutput(t, plan, "protected_guard", private)
	checkOutput(t, plan, "guard_failures", map[string]any{"caught": binding.mark != "null", "short": binding.mark != `""` && disabled})
}
