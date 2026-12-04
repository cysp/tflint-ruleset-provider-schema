//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testReversedSets(t *testing.T) {
	t.Helper()
	root := fixture(t, "reversed_sets")
	enableConversions(t, root, "")
	path := filepath.Join(root, "main.tf")
	input := string(read(t, path))

	for _, repaired := range []bool{false, true} {
		if repaired {
			write(t, path, []byte(strings.ReplaceAll(input, statusTypo, "disabled")))
		}

		for _, sample := range []struct{ guard, key string }{{}, {"true", "a"}, {"false", "z"}, {"null", "a"}, {"null", "z"}, {"null", "m"}, {"true", "m"}} {
			for _, private := range []string{"a", "z"} {
				vars := `private = "` + private + `"` + "\n"
				if sample.guard != "" {
					vars += "q = " + sample.guard + "\n" + `s = "` + sample.key + `"` + "\n"
				}

				write(t, filepath.Join(root, "inputs.auto.tfvars"), []byte(vars))

				want := reversedSetFindings(sample.guard, sample.key, repaired)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				if sample.guard != "" {
					checkReversedSetPlan(t, terraformPlan(t, root), sample.guard, sample.key, private, repaired)
				}
			}
		}
	}
}

func reversedSetFindings(guard, key string, repaired bool) []finding {
	if repaired {
		return nil
	}

	spans := []string{"39,39-48", "43,36-45", "75,54-63"} // membership and nonzero length
	if key == "z" {
		spans = append(spans, "23,46-55")
	}

	if key == "z" || guard == "null" {
		spans = append(spans, "27,48-57", "31,60-69", "35,56-65")
	}

	if key != "" && key != "m" {
		spans = append(spans, "47,37-46")
	}

	if guard != "" && guard != "null" {
		spans = append(spans, "51,68-77")
	}

	if guard != "" && (guard != "null" || key == "m") {
		spans = append(spans, "65,48-57", "70,57-66")
	}

	var findings []finding
	for _, span := range spans {
		findings = append(findings, finding{"reversed_sets/main.tf:" + span, `"` + statusTypo + `". Did you mean "disabled"?`})
	}

	return findings
}

func checkReversedSetPlan(t *testing.T, plan tfjson.Plan, guard, key, private string, repaired bool) {
	t.Helper()

	field := func(bad bool) map[string]any {
		if bad {
			return map[string]any{"id": "m", "disabled": repaired}
		}

		return map[string]any{"id": "healthy", "disabled": true}
	}
	second := key == "z" || guard == "null"
	checkOutput(t, plan, "direct", field(key == "z"))
	checkOutput(t, plan, "choice", field(second))
	checkOutput(t, plan, "nested", field(second))
	checkOutput(t, plan, "member", field(true))
	checkOutput(t, plan, "length", field(true))
	checkOutput(t, plan, "two", field(key != "m"))
	checkOutput(t, plan, "caught", field(guard != "null"))
	checkOutput(t, plan, "private", field(private == "z"))
	checkOutput(t, plan, "recovered_length", field(true))
	checkOutput(t, plan, "recovered_member", field(guard != "null" || key == "m"))
	checkOutput(t, plan, "recovered_reverse_member", field(guard != "null" || key == "m"))

	rows := []any{field(second)}
	if key == "m" && guard != "null" {
		rows = []any{}
	}

	checkOutput(t, plan, "rows", rows)
}
