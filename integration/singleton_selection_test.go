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
				t.Setenv("TF_VAR_number", "12")
				t.Cleanup(func() { write(t, filepath.Join(root, "binding.auto.tfvars"), nil) })

				var caught any = "caught"

				withKey := want

				if key == "bold" {
					t.Setenv("TF_VAR_maybe", key)

					caught = repaired
					if !repaired {
						withKey = append(withKey, finding{"singleton_selection/main.tf:37,39-48", message})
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

				checkOutput(t, plan, "numeric", true)

				for _, failed := range []string{"different", "default_failed", "invalid_row"} {
					checkOutput(t, plan, failed, "caught")
				}

				checkOutput(t, plan, "shadowed", []any{"caught"})
				checkOutput(t, plan, "caught", caught)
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
