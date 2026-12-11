//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testProjectedSequence(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "projected_sequence"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")
	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	for _, repaired := range []bool{false, true} {
		if repaired {
			p := filepath.Join(root, "main.tf")
			write(t, p, []byte(strings.ReplaceAll(string(read(t, p)), statusTypo, "disabled")))
		}

		for _, byline := range []string{"unset", "false", "true"} {
			for _, private := range []bool{false, true} {
				t.Run("repaired="+strconv.FormatBool(repaired)+"/byline="+byline+"/private="+strconv.FormatBool(private), func(t *testing.T) {
					inputs := "private = " + strconv.FormatBool(private) + "\n"

					if byline != "unset" {
						other := "status"
						if byline == "true" {
							other = "byline"
						}

						inputs += "byline = " + byline + "\nother = " + strconv.Quote(other) + "\n"
					}

					write(t, filepath.Join(root, "inputs.auto.tfvars"), []byte(inputs))

					managed, outputs := projectedFindings(byline, repaired)

					write(t, config, provider)
					t.Run("provider", func(t *testing.T) { checkLint(t, root, managed) })
					write(t, config, declared)
					t.Run("declared", func(t *testing.T) {
						checkFindings(t, root, conversionRule, "warning", "The declared object type", outputs)
					})

					if byline != "unset" {
						checkProjectedPlan(t, terraformPlan(t, root), byline == "true", private, repaired)
					}
				})
			}
		}
	}
}

func projectedFindings(byline string, repaired bool) ([]finding, []finding) {
	if repaired {
		return nil, nil
	}

	const (
		file = "projected_sequence/main.tf:"
		hint = `"` + statusTypo + `". Did you mean "disabled"?`
	)

	managedSpans := []string{"90,21-86"}
	spans := []string{
		"46,18-27", "47,54-63", "48,69-78", "49,53-62", "50,42-51", "52,32-41", "53,22-31", "54,35-44", "58,25-34", "61,58-67", "62,102-111", "111,63-72", "126,135-144",
		"150,53-62", "155,58-67", "160,25-34",
	}

	if byline == "unset" {
		spans = append(spans, "116,11-72", "121,11-86")
	} else {
		spans = append(spans, "116,36-44", "121,50-58")
	}

	switch byline {
	case "false":
		spans = append(spans, "59,25-34", "60,25-34", "63,109-118")
		managedSpans = append(managedSpans, "100,21-93")
	case "true":
		spans = append(spans, "55,35-44", "56,45-54", "57,60-69", "131,52-61")
	}

	outputs := make([]finding, 0, len(spans))
	for _, span := range spans {
		outputs = append(outputs, finding{file + span, hint})
	}

	managed := make([]finding, 0, len(managedSpans))
	for _, span := range managedSpans {
		managed = append(managed, finding{file + span, hint})
	}

	return managed, outputs
}

func checkProjectedPlan(t *testing.T, plan tfjson.Plan, byline, private, repaired bool) {
	t.Helper()

	good := map[string]any{"id": "good", "disabled": true}
	bad := map[string]any{"id": "bad", "disabled": repaired}

	optional, caughtRow := good, bad
	if byline {
		optional, caughtRow = bad, good
	}

	checkOutput(t, plan, "more_than_one", optional)
	checkOutput(t, plan, "encoded", bad)
	checkOutput(t, plan, "mixed_lists", good)
	checkOutput(t, plan, "mixed_true", bad)
	checkOutput(t, plan, "ordered_ids", bad)
	checkOutput(t, plan, "at_least_two", bad)
	checkOutput(t, plan, "nested", bad)

	for _, name := range []string{"direct", "ordered"} {
		checkOutput(t, plan, name, []any{map[string]any{"disabled": repaired}})
	}

	checkOutput(t, plan, "rows", []any{
		bad, bad, bad, bad, bad, good, // exact values and tuple/list equality
		bad, bad, bad, optional, optional, optional, // cardinality and order
		bad, caughtRow, caughtRow, // skipping the body and catching failures
		bad, bad, caughtRow, // list conversion and its reachable fallback
	})

	if private {
		checkOutput(t, plan, "private", bad)
	} else {
		checkOutput(t, plan, "private", good)
	}

	change := plan.OutputChanges["deferred"]
	if change == nil || change.AfterUnknown != true {
		t.Errorf("expected an apply-time row, got %#v", change)
	}

	caught := []any{good}
	if !byline {
		caught = append(caught, bad)
	}

	checkOutput(t, plan, "fields", []any{[]any{good, bad}, caught})
}
