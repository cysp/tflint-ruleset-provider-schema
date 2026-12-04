//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testProtectedComposition(t *testing.T) {
	t.Helper()
	root := fixture(t, "protected_composition")
	enableConversions(t, root, "")

	path := filepath.Join(root, "main.tf")

	const message = `"` + statusTypo + `". Did you mean "disabled"?`

	for _, corrected := range []bool{false, true} {
		want := []finding{
			{"protected_composition/main.tf:17,15-35", message},
			{"protected_composition/main.tf:23,15-45", message},
			{"protected_composition/main.tf:29,15-34", message},
			{"protected_composition/main.tf:53,15-29", message},
			{"protected_composition/main.tf:59,15-47", message},
			{"protected_composition/prefix.tf:13,15-57", message},
			{"protected_composition/prefix.tf:18,23-39", message},
			{"protected_composition/prefix.tf:24,15-32", message},
			{"protected_composition/prefix.tf:42,15-45", message},
			{"protected_composition/prefix.tf:47,19-89", message},
			{"protected_composition/values.tf:12,15-34", message},
			{"protected_composition/values.tf:40,15-43", message},
		}

		if corrected {
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))

			want = nil
		}

		t.Run("unbound", func(t *testing.T) {
			checkFindings(t, root, conversionRule, "warning", "The declared object type", want)
		})

		for _, pick := range []string{"false", "true"} {
			t.Run(pick, func(t *testing.T) {
				t.Setenv("TF_VAR_pick", pick)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				t.Setenv("TF_VAR_index", "1")
				plan := terraformPlan(t, root)

				rows := []any{map[string]any{"disabled": false}}
				if corrected {
					rows = append(rows, map[string]any{"disabled": true})
				}

				for _, name := range []string{"member", "nested", "first_success", "tuple_index", "computed_index"} {
					checkOutput(t, plan, name, rows)
				}

				selected := []any{}
				if pick == "true" {
					selected = rows
				}

				checkOutput(t, plan, "caught_error", selected)
				checkOutput(t, plan, "selected_member", selected)
				checkOutput(t, plan, "protected_index", selected)
				checkOutput(t, plan, "tuple_sibling_error", selected)

				for _, name := range []string{"prefix", "prefix_alias", "filtered_prefix", "nested_prefix", "unconverted_tail"} {
					checkOutput(t, plan, name, map[string]any{"disabled": corrected})
				}

				for _, name := range []string{"shifted", "filtered_shifted"} {
					checkOutput(t, plan, name, map[string]any{"disabled": corrected && pick == "false"})
				}

				ranked := []any{map[string]any{"disabled": corrected}}
				if pick == "true" {
					ranked = append([]any{map[string]any{"disabled": false}}, ranked...)
				}

				checkOutput(t, plan, "ranked_values", ranked)
				checkOutput(t, plan, "ranked_first", ranked[0])
				checkOutput(t, plan, "reverse_first", ranked[len(ranked)-1])
				checkOutput(t, plan, "reverse_shifted", ranked[0])
				checkOutput(t, plan, "one_optional", pick == "false")
				checkOutput(t, plan, "reverse_invalid", pick == "false")
				checkOutput(t, plan, "distinct_keys", pick == "false")
				checkOutput(t, plan, "valid_rows", pick == "false")
				checkOutput(t, plan, "tail_succeeds", pick == "false")
				checkOutput(t, plan, "missing_index", []any{})
				checkOutput(t, plan, "unknown_index", []any{})
			})
		}
	}
}
