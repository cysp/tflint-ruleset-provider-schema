//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testNullableChoices(t *testing.T) {
	t.Helper()
	root := fixture(t, "nullable_choices")
	enableConversions(t, root, "")

	for _, repaired := range []bool{false, true} {
		if repaired {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, guard := range []string{"unset", "null", "false", "true"} {
			t.Run(guard, func(t *testing.T) {
				if guard != "unset" {
					t.Setenv("TF_VAR_tail", "true")

					path := filepath.Join(root, "guard.auto.tfvars")
					write(t, path, []byte("guard = "+guard+"\n"))
					t.Cleanup(func() { write(t, path, nil) })
				}

				want := nullableChoiceFindings(guard, repaired)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				if guard == "unset" {
					return
				}

				checkNullablePlan(t, terraformPlan(t, root), guard, repaired)
			})
		}
	}
	// Repair the independent outer key after verifying it survived the row repairs.
	path := filepath.Join(root, "selection.tf")
	write(t, path, []byte(strings.Replace(string(read(t, path)), "sibling = true", "", 1)))
	checkFindings(t, root, conversionRule, "warning", "The declared object type", nil)
}

func nullableChoiceFindings(guard string, repaired bool) []finding {
	findings := []finding{{"nullable_choices/selection.tf:24,5-12", `"sibling".`}}
	if repaired {
		return findings
	}

	const hint = `"` + statusTypo + `". Did you mean "disabled"?`

	spans := []string{"21,23-85", "26,11-87", "72,11-119"}
	if guard == "true" || guard == "false" {
		spans = append(spans, "5,11-113", "9,23-108", "13,23-88", "17,23-78", "40,23-83", "44,23-83", "56,11-71", "61,24-84")
	}

	switch guard {
	case "false":
		spans = append(spans, "31,11-99")
	case "true":
		spans = append(spans, "48,23-51,5", "66,11-121")
	}

	if guard == "true" || guard == "false" {
		for _, span := range []string{"2,31-116", "6,31-116", "10,24-109", "14,24-109", "18,31-116", "25,15-117"} {
			findings = append(findings, finding{"nullable_choices/selection.tf:" + span, hint})
		}
	}

	findings = append(findings, finding{"nullable_choices/set_operands.tf:20,23-96", hint}, finding{"nullable_choices/set_operands.tf:25,11-115", hint})
	if guard == "true" || guard == "false" {
		findings = append(findings, finding{"nullable_choices/set_operands.tf:12,23-108", hint}, finding{"nullable_choices/set_operands.tf:16,113-128", hint})
	}

	for _, span := range spans {
		findings = append(findings, finding{"nullable_choices/main.tf:" + span, hint})
	}

	return findings
}

func checkNullablePlan(t *testing.T, plan tfjson.Plan, guard string, repaired bool) {
	t.Helper()

	bad := map[string]any{"id": "b", "disabled": repaired}
	good := map[string]any{"id": "g", "disabled": false}

	selected := bad
	if guard == "null" {
		selected = good
	}

	for _, kind := range []string{"object", "map", "list", "tuple", "default"} {
		checkOutput(t, plan, "selected_"+kind, guard != "null")
	}

	checkOutput(t, plan, "ordinary_sibling", map[string]any{"row": selected})
	checkOutput(t, plan, "known_length", map[string]any{"id": "b", "disabled": repaired, "tag": true})
	checkOutput(t, plan, "folded_index", selected)
	checkOutput(t, plan, "folded_operand", guard != "null")
	checkOutput(t, plan, "caught_index", bad)
	checkOutput(t, plan, "caught_match", selected)
	checkOutput(t, plan, "caught_conversion", selected)
	checkOutput(t, plan, "wrapped_object", selected)
	checkOutput(t, plan, "wrapped_list", selected)
	checkOutput(t, plan, "can_lookup", guard != "null")
	checkOutput(t, plan, "can_coalesce", guard != "null")
	checkOutput(t, plan, "can_shared", true)
	checkOutput(t, plan, "compatible_children", true)
	checkOutput(t, plan, "caught_single", selected)
	checkOutput(t, plan, "can_single", guard != "null")
	checkOutput(t, plan, "single_choice", bad)

	if guard == "false" {
		checkOutput(t, plan, "ambiguous_length", bad)
	} else {
		checkOutput(t, plan, "ambiguous_length", good)
	}

	if guard == "true" {
		checkOutput(t, plan, "incompatible", map[string]any{"id": true, "disabled": repaired})
		checkOutput(t, plan, "wrapped_type", map[string]any{"id": true, "disabled": repaired})
	} else {
		checkOutput(t, plan, "incompatible", good)
		checkOutput(t, plan, "wrapped_type", good)
	}
}
