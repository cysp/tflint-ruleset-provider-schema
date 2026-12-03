//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

const statusTypo = "disbaled" //nolint:misspell // The authored key in the downstream fixture.

func testTryFallback(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "try"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	path := filepath.Join(root, "main.tf")

	template := string(read(t, path))
	for _, test := range []struct {
		name, key string
		corrected bool
	}{
		{"missing", `"status"`, false},
		{"present", `"title"`, false},
		{"unknown", "terraform_data.pending.id", false},
		{"corrected", `"status"`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.ReplaceAll(template, `visibility["status"]`, "visibility["+test.key+"]")
			if test.corrected {
				source = strings.ReplaceAll(source, statusTypo, "disabled")
			}

			write(t, path, []byte(source))

			plan := terraformPlan(t, root)

			if test.name == "unknown" {
				for _, name := range []string{"provider_disabled", "declared", "explicit"} {
					output := plan.OutputChanges[name]
					if output == nil || output.AfterUnknown != true {
						t.Errorf("planned %s = %+v, want unknown", name, output)
					}
				}
			} else {
				disabled := test.corrected || test.name == "present"
				checkOutput(t, plan, "provider_disabled", disabled)
				checkOutput(t, plan, "declared", map[string]any{"disabled": disabled})
				checkOutput(t, plan, "explicit", map[string]any{"disabled": disabled})
			}

			var providerWant, declaredWant []finding

			if test.name == "missing" {
				const message = `"` + statusTypo + `". Did you mean "disabled"?`

				providerWant = []finding{{"try/main.tf:26,12-29,4", message}}
				declaredWant = []finding{{"try/main.tf:36,11-63", message}, {"try/main.tf:40,53-61", message}}
			}

			write(t, config, provider)
			t.Run("provider", func(t *testing.T) { checkLint(t, root, providerWant) })
			write(t, config, declared)
			t.Run("declared", func(t *testing.T) {
				checkFindings(t, root, conversionRule, "warning", "The declared object type", declaredWant)
			})
		})
	}
}
