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
}

func nullableChoiceFindings(guard string, repaired bool) []finding {
	if repaired {
		return nil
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

	var findings []finding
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
