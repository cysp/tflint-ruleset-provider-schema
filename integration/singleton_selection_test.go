//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testSingletonSelection(t *testing.T) {
	t.Helper()
	root := fixture(t, "singleton_selection")
	enableConversions(t, root, "")

	const message = `"` + statusTypo + `". Did you mean "disabled"?`

	want := []finding{
		{"singleton_selection/main.tf:10,11-31", message},
		{"singleton_selection/main.tf:15,25-34", message},
		{"singleton_selection/main.tf:20,11-43", message},
		{"singleton_selection/main.tf:25,11-41", message},
		{"singleton_selection/main.tf:65,32-41", message},
		{"singleton_selection/main.tf:70,11-53", message},
		{"singleton_selection/main.tf:79,40-49", message},
		{"singleton_selection/main.tf:95,11-35", message},
		{"singleton_selection/main.tf:100,11-30", message},
		{"singleton_selection/main.tf:130,23-61", message},
		{"singleton_selection/main.tf:134,23-66", message},
		{"singleton_selection/main.tf:139,11-30", message},
		{"singleton_selection/main.tf:147,19-51", message},
		{"singleton_selection/main.tf:114,15-88", message},
	}

	for _, repaired := range []bool{false, true} {
		if repaired {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))

			want = nil
		}

		checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

		for _, key := range []string{"bold", "italic"} {
			t.Run(key, func(t *testing.T) {
				t.Setenv("TF_VAR_key", key)
				t.Setenv("TF_VAR_name", key)
				t.Setenv("TF_VAR_number", "12")
				t.Cleanup(func() { write(t, filepath.Join(root, "binding.auto.tfvars"), nil) })

				var caught any = "caught"

				withKey := want

				if key == "bold" {
					t.Setenv("TF_VAR_maybe", key)

					caught = repaired
					if !repaired {
						withKey = append(withKey, finding{"singleton_selection/main.tf:37,39-48", message},
							finding{"singleton_selection/main.tf:118,23-63", message},
							finding{"singleton_selection/main.tf:126,23-62", message}, finding{"singleton_selection/main.tf:143,23-62", message})
					}
				} else {
					write(t, filepath.Join(root, "binding.auto.tfvars"), []byte("maybe = null\n"))
				}

				t.Setenv("TF_VAR_private_key", key)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", withKey)

				plan := terraformPlan(t, root)
				for _, output := range []string{"selected", "inline", "lookup", "zipped", "private", "aliased", "normalized"} {
					checkOutput(t, plan, output, map[string]any{"disabled": repaired})
				}

				for _, output := range []string{"sole", "zeroth"} {
					checkOutput(t, plan, output, map[string]any{"disabled": repaired, "note": key})
				}

				checkOutput(t, plan, "outside", "caught")
				checkOutput(t, plan, "incompatible", false)
				checkOutput(t, plan, "numeric", true)

				for _, failed := range []string{"different", "default_failed", "invalid_row"} {
					checkOutput(t, plan, failed, "caught")
				}

				checkOutput(t, plan, "shadowed", []any{"caught"})
				checkOutput(t, plan, "caught", caught)
				checkOutput(t, plan, "maybe_one", caught)
				checkOutput(t, plan, "maybe_index", caught)
				checkOutput(t, plan, "nonnull_one", true)
				checkOutput(t, plan, "nonnull_index", true)
				checkOutput(t, plan, "sole_tuple", []any{map[string]any{"disabled": repaired, "note": key}})
				checkOutput(t, plan, "nullable_tuple", caught)
				checkOutput(t, plan, "positional_tuple", repaired)
				checkOutput(t, plan, "wrong_position", false)
				checkOutput(t, plan, "wrong_length", false)
				checkOutput(t, plan, "sole_with_private_value", map[string]any{"disabled": repaired, "note": key})
			})
		}
	}

	t.Run("cyclic member", func(t *testing.T) {
		// TFLint still invokes the rule on a module being edited with a cycle.
		path := filepath.Join(root, "main.tf")
		write(t, path, []byte(`variable "key" { type = string }
locals {
  table = { (var.key) = local.table[var.key] }
}
output "value" {
  type  = object({ enabled = optional(bool) })
  value = local.table[var.key]
}
`))
		checkFindings(t, root, conversionRule, "warning", "The declared object type", nil)
	})
}
