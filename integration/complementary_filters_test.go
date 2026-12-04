//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testComplementaryFilters(t *testing.T) {
	t.Helper()

	root := fixture(t, filepath.Join("contentful", "complementary_filters"))

	const lock = ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	config := filepath.Join(root, ".tflint.hcl")
	managed := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	for _, repaired := range []bool{false, true} {
		if repaired {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, binding := range []struct {
			pick, nullable string
			hidden         bool
		}{
			{"", "", false},
			{"", "", true},
			{"false", "false", false},
			{"true", "true", true},
			{"false", "null", true},
		} {
			t.Run("pick="+binding.pick+"/nullable="+binding.nullable+"/hidden="+strconv.FormatBool(binding.hidden), func(t *testing.T) {
				args := "hidden = " + strconv.FormatBool(binding.hidden) + "\n"
				if binding.pick != "" {
					args += "pick = " + binding.pick + "\nnullable = " + binding.nullable + "\n"
				}

				write(t, filepath.Join(root, "choices.auto.tfvars"), []byte(args))

				resource, outputs := filterFindings(repaired, binding.pick, binding.nullable)

				write(t, config, managed)
				t.Run("managed", func(t *testing.T) { checkLint(t, root, resource) })
				write(t, config, declared)
				t.Run("declared", func(t *testing.T) {
					checkFindings(t, root, conversionRule, "warning", "The declared object type", outputs)
				})

				if binding.pick != "" {
					plan := terraformPlan(t, root)
					bad := map[string]any{"id": "m", "name": "Main", "type": "Symbol", "localized": false, "required": false, "disabled": repaired}
					good := map[string]any{"id": "z", "name": "Other", "type": "Symbol", "localized": false, "required": false, "disabled": true}

					checkOutput(t, plan, "managed", []any{repaired})
					checkOutput(t, plan, "selected", []any{bad})
					checkOutput(t, plan, "by_position", bad)
					checkOutput(t, plan, "caught", binding.nullable != "null")

					byKey := []any{}
					if binding.nullable != "null" {
						byKey = append(byKey, bad)
					}

					checkOutput(t, plan, "nullable_match", byKey)
					checkOutput(t, plan, "independent", byKey)

					selectedRow := func(chosen bool) []any {
						if chosen {
							return []any{bad}
						}

						return []any{good}
					}
					checkOutput(t, plan, "different", selectedRow(binding.pick == "true"))
					checkOutput(t, plan, "protected", selectedRow(binding.hidden))
				}
			})
		}
	}
}

func filterFindings(repaired bool, pick, nullable string) ([]finding, []finding) {
	if repaired {
		return nil, nil
	}

	const (
		path = "complementary_filters/main.tf:"
		hint = `"` + statusTypo + `". Did you mean "disabled"?`
	)

	outputs := []finding{{path + "43,11-25", hint}, {path + "48,11-79", hint}}
	if pick == "true" {
		outputs = append(outputs, finding{path + "53,96-99", hint})
	}

	if nullable == "true" || nullable == "false" {
		outputs = append(outputs, finding{path + "57,117-120", hint}, finding{path + "68,60-69", hint}, finding{path + "73,37-46", hint})
	}

	return []finding{{path + "36,21-35", hint}}, outputs
}
