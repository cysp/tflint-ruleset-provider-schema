//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testFoldedGuards(t *testing.T) {
	t.Helper()

	root := fixture(t, "folded_guards")
	enableConversions(t, root, "")

	for _, repaired := range []bool{false, true} {
		if repaired {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, binding := range []struct {
			name, variables string
			comparisonOK    bool
			logicalOK       bool
		}{
			{"unbound", "", false, false},
			{"both fail", "choice = null\ntext = \"invalid\"\n", false, false},
			{"both succeed", "choice = true\ntext = \"true\"\n", true, true},
			{"null choice", "choice = null\ntext = \"false\"\n", false, true},
			{"invalid text", "choice = false\ntext = \"invalid\"\n", true, false},
		} {
			t.Run(binding.name, func(t *testing.T) {
				write(t, filepath.Join(root, "inputs.auto.tfvars"), []byte(binding.variables))
				want := foldedGuardFindings(binding.comparisonOK, binding.logicalOK, repaired)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				if binding.variables != "" {
					checkFoldedGuardPlan(t, root, binding.comparisonOK, binding.logicalOK, repaired)
				}
			})
		}
	}
}

func foldedGuardFindings(comparisonOK, logicalOK, repaired bool) []finding {
	if repaired {
		return nil
	}

	spans := []string{"29,24-33"}
	if comparisonOK {
		spans = append(spans, "13,24-33", "17,24-33", "33,30-39", "37,30-39", "42,11-59", "47,11-79")
	}

	if logicalOK {
		spans = append(spans, "21,24-33", "25,24-33")
	}

	var want []finding

	for _, span := range spans {
		want = append(want, finding{"folded_guards/main.tf:" + span, `"` + statusTypo + `". Did you mean "disabled"?`})
	}

	return want
}

func checkFoldedGuardPlan(t *testing.T, root string, comparisonOK, logicalOK, repaired bool) {
	t.Helper()

	plan := terraformPlan(t, root)
	bad := map[string]any{"id": "m", "disabled": repaired}
	good := map[string]any{"id": "z", "disabled": true}

	comparison, logical := good, good
	if comparisonOK {
		comparison = bad
	}

	if logicalOK {
		logical = bad
	}

	for _, name := range []string{"null_comparison", "number_comparison", "fallible_index", "fallible_length"} {
		checkOutput(t, plan, name, comparison)
	}

	checkOutput(t, plan, "and_conversion", logical)
	checkOutput(t, plan, "or_conversion", logical)
	checkOutput(t, plan, "short_circuit", bad)
	checkOutput(t, plan, "partial_number_index", comparisonOK)
	checkOutput(t, plan, "partial_length_index", comparisonOK)
}
