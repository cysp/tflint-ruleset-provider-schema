//go:build integration

package integration_test

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func testNormalizedIterator(t *testing.T) {
	t.Helper()
	root := fixture(t, "normalized_iterator")
	enableConversions(t, root, "")

	const hint = `"` + statusTypo + `". Did you mean "disabled"?`

	want := []finding{
		{"normalized_iterator/main.tf:12,56-68", hint},
		{"normalized_iterator/main.tf:13,61-84", hint},
		{"normalized_iterator/main.tf:14,62-97", hint},
		{"normalized_iterator/main.tf:15,82-87", hint},
		{"normalized_iterator/main.tf:16,76-105", hint},
		{"normalized_iterator/main.tf:18,52-89", hint},
		{"normalized_iterator/main.tf:19,52-83", hint},
		{"normalized_iterator/main.tf:53,50-91", hint},
		{"normalized_iterator/main.tf:70,7-21", hint},
		{"normalized_iterator/main.tf:76,7-10", hint},
		{"normalized_iterator/main.tf:87,7-27", hint},
		{"normalized_iterator/main.tf:93,7-10", hint},
	}

	for _, corrected := range []bool{false, true} {
		if corrected {
			path := filepath.Join(root, "main.tf")
			fix := strings.NewReplacer(statusTypo, "disabled", strings.ToUpper(statusTypo), "DISABLED", `"disba"`, `"disab"`)
			write(t, path, []byte(fix.Replace(string(read(t, path)))))

			want = nil
		}

		checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

		for _, key := range []string{"TITLE", "STATUS"} {
			t.Run(key, func(t *testing.T) {
				t.Setenv("TF_VAR_hidden_key", key)
				t.Setenv("TF_VAR_public_key", key)
				t.Setenv("TF_VAR_pick", strconv.FormatBool(key == "STATUS"))

				text := "invalid"
				if key == "TITLE" {
					text = "true"
				}

				t.Setenv("TF_VAR_text", text)

				expected := slices.Clone(want)
				if key == "STATUS" && !corrected {
					expected = append(expected, finding{"normalized_iterator/main.tf:33,50-73", hint})
				}

				checkFindings(t, root, conversionRule, "warning", "The declared object type", expected)

				plan := terraformPlan(t, root)
				checkOutput(t, plan, "default_conversion", []any{key == "TITLE"})
				checkOutput(t, plan, "acceptance", map[string]any{
					"default": []any{key != "STATUS"}, "sibling": []any{key != "STATUS"}, "safe": []any{true},
				})

				for _, output := range []string{"trimmed", "trimmed_control"} {
					checkOutput(t, plan, output, map[string]any{"disabled": corrected, "note": "literal"})
				}
				// Terraform and the plugin can use different Unicode tables for these operations.
				checkOutput(t, plan, "unicode_keys", map[string]any{"width": []any{true}, "slice": []any{true}, "lower": []any{true}, "upper": []any{true}})
				checkOutput(t, plan, "formatted", corrected)
				checkOutput(t, plan, "formatted_control", corrected)
				checkOutput(t, plan, "trimmed_protected", key == "STATUS" && corrected)
				checkOutput(t, plan, "flags", map[string]any{
					"constructed": []any{corrected}, "indexed": []any{false, corrected},
					"lookup": []any{false, corrected}, "hoisted": []any{corrected},
					"nullable": []any{corrected}, "no_default": []any{corrected},
					"shadowed": []any{[]any{corrected}}, "filtered": []any{}, "failed": []any{false},
					"map_default": []any{false},
				})
				checkOutput(t, plan, "protected", []any{key == "STATUS" && corrected})
				checkOutput(t, plan, "selection", []any{key == "STATUS" && corrected})
			})
		}
	}
}
