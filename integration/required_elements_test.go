//go:build integration

package integration_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testRequiredElements(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "required_elements"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	const message = `"` + statusTypo + `". Did you mean "disabled"?`

	for _, corrected := range []bool{false, true} {
		if corrected {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, pick := range []string{"unset", "false", "true"} {
			t.Run(pick, func(t *testing.T) {
				if pick != "unset" {
					t.Setenv("TF_VAR_pick", pick)
				}

				var providerWant, declaredWant []finding
				if !corrected {
					providerWant = []finding{
						{"required_elements/main.tf:54,12-56,24", message},
						{"required_elements/object_values.tf:17,21-31", message},
					}
					declaredWant = []finding{
						{"required_elements/main.tf:25,11-49", message},
						{"required_elements/main.tf:30,11-49", message},
						{"required_elements/main.tf:39,7-16", message},
						{"required_elements/main.tf:70,11-108", message},
						{"required_elements/object_values.tf:30,11-21", message},
					}

					if pick == "false" {
						declaredWant = append(declaredWant, finding{"required_elements/main.tf:65,11-56", message})
					}

					if pick == "true" {
						declaredWant = append(declaredWant, finding{"required_elements/main.tf:44,11-80", message})
					}
				}

				write(t, config, provider)
				t.Run("provider", func(t *testing.T) { checkLint(t, root, providerWant) })
				write(t, config, declared)
				t.Run("declared", func(t *testing.T) {
					checkFindings(t, root, conversionRule, "warning", "The declared object type", declaredWant)
				})

				if pick == "unset" {
					return
				}

				checkElementPlan(t, terraformPlan(t, root), corrected, pick == "true")
			})
		}
	}
}

func checkElementPlan(t *testing.T, plan tfjson.Plan, corrected, pick bool) {
	t.Helper()
	checkOutput(t, plan, "second", corrected)
	checkOutput(t, plan, "ranked_flag", corrected)

	order := []any{"second"}
	if pick {
		order = []any{"first", "second"}
	}

	checkOutput(t, plan, "field_order", order)
	checkOutput(t, plan, "shifted_index", map[string]any{"disabled": corrected && !pick})

	one := []any{map[string]any{"disabled": false}}
	required := one

	if corrected {
		required = append(slices.Clone(one), map[string]any{"disabled": true})
	}

	for _, name := range []string{"append", "prepend", "filtered"} {
		checkOutput(t, plan, name, required)
	}

	optional, sameType := required, required
	if corrected && !pick {
		optional = one
		sameType = required[1:]
	}

	checkOutput(t, plan, "conditional_only", optional)
	checkOutput(t, plan, "same_list_type", sameType)
}
