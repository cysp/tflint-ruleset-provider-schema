//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testProtectedLength(t *testing.T) {
	t.Helper()

	const message = `"` + statusTypo + `". Did you mean "disabled"?`

	for _, binding := range []struct {
		name      string
		pick      string
		tfvars    string
		planError string
	}{
		{name: "unset"},
		{name: "false", pick: "false"},
		{name: "true", pick: "true", tfvars: "nullable_pick = false\noutput_pick = true\n"},
		{name: "null output guard", pick: "false", tfvars: "output_pick = null\n", planError: "Null condition"},
	} {
		t.Run(binding.name, func(t *testing.T) {
			root := fixture(t, "protected_length")
			enableConversions(t, root, "")

			if binding.pick != "" {
				for _, name := range []string{"pick", "public_pick", "public_nonnull"} {
					t.Setenv("TF_VAR_"+name, binding.pick)
				}
			}

			if binding.tfvars != "" {
				write(t, filepath.Join(root, "terraform.tfvars"), []byte(binding.tfvars))
			}

			want := []finding{
				{"protected_length/conditional.tf:8,15-78", message},
				{"protected_length/conditional.tf:13,23-79", message},
				{"protected_length/main.tf:16,15-25", message},
				{"protected_length/main.tf:21,23-61", message},
				{"protected_length/main.tf:30,7-16", message},
				{"protected_length/main.tf:56,15-95", message},
				{"protected_length/main.tf:78,23-106", message},
			}

			for _, corrected := range []bool{false, true} {
				if corrected {
					for _, name := range []string{"main.tf", "conditional.tf"} {
						path := filepath.Join(root, name)
						write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
					}

					want = nil
				}

				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				switch {
				case binding.planError != "":
					checkPlanError(t, root, binding.planError)
				case binding.pick != "":
					checkProtectedPlan(t, terraformPlan(t, root), binding.pick == "true", corrected)
				}
			}
		})
	}

	t.Run("invalid mandatory row", func(t *testing.T) {
		root := fixture(t, "invalid_filtered_tuple")
		enableConversions(t, root, "")

		for _, pick := range []string{"false", "true"} {
			t.Setenv("TF_VAR_pick", pick)
			checkFindings(t, root, conversionRule, "warning", "The declared object type", nil)

			checkPlanError(t, root, "Invalid index")
		}
	})
}

func checkPlanError(t *testing.T, root, summary string) {
	t.Helper()

	output := run(t, root, 1, "terraform", "plan", "-json", "-input=false", "-refresh=false")
	if !strings.Contains(string(output), summary) {
		t.Fatalf("expected plan error %q: %s", summary, output)
	}
}

func checkProtectedPlan(t *testing.T, plan tfjson.Plan, pick, corrected bool) {
	t.Helper()

	base := map[string]any{"disabled": false}
	repaired := map[string]any{"disabled": corrected}
	members := []any{base}

	if corrected {
		members = append(members, repaired)
	}

	for _, name := range []string{"flags", "original", "wrapped"} {
		checkOutput(t, plan, name, members)
	}

	appended := []any{base, repaired}
	filtered := []any{repaired}
	optional := []any{base}

	if pick {
		appended = append(appended, base)
		filtered = members
		optional = members
	}

	checkOutput(t, plan, "append", appended)
	checkOutput(t, plan, "filtered", filtered)
	checkOutput(t, plan, "conditional_only", optional)
	checkOutput(t, plan, "nullable_call_succeeds", pick)
	checkOutput(t, plan, "conditional_call_succeeds", pick)
	checkOutput(t, plan, "conditional_member", []any{repaired})
	checkOutput(t, plan, "nonnull_call", []any{repaired})
	checkOutput(t, plan, "conversion_succeeds", !pick)
	checkOutput(t, plan, "aliased_conversion_succeeds", !pick)
	checkOutput(t, plan, "first", map[string]any{"disabled": !pick && corrected})
}
