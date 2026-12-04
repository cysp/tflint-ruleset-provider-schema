//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testCollectionProjections(t *testing.T) {
	t.Helper()
	root := fixture(t, "collection_projections")
	enableConversions(t, root, "")

	const hint = `"` + statusTypo + `". Did you mean "disabled"?`

	for _, repaired := range []bool{false, true} {
		if repaired {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, binding := range []string{"unset", "false", "true"} {
			t.Run(binding, func(t *testing.T) {
				if binding != "unset" {
					t.Setenv("TF_VAR_pick", binding)
				}

				var want []finding
				if !repaired {
					want = []finding{
						{"collection_projections/main.tf:28,11-53", hint},
						{"collection_projections/main.tf:33,11-29", hint},
						{"collection_projections/main.tf:38,11-41", hint},
						{"collection_projections/nested_groups.tf:3,11-45", hint},
						{"collection_projections/main.tf:82,11-58", hint},
						{"collection_projections/main.tf:98,27-113", hint},
						{"collection_projections/main.tf:104,11-106,5", hint},
						{"collection_projections/set_order.tf:11,11-50", hint},
						{"collection_projections/main.tf:135,15-66", hint},
					}

					if binding == "false" {
						want = append(want,
							finding{"collection_projections/main.tf:43,11-41", hint},
							finding{"collection_projections/nested_groups.tf:8,11-45", hint},
							finding{"collection_projections/set_order.tf:16,11-50", hint},
						)
					}
				}

				for _, hidden := range []bool{false, true} {
					t.Setenv("TF_VAR_hidden", strconv.FormatBool(hidden))
					checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

					if binding == "unset" {
						continue
					}

					checkProjectionPlan(t, terraformPlan(t, root), repaired, binding == "true", hidden)
				}
			})
		}
	}
}

func checkProjectionPlan(t *testing.T, plan tfjson.Plan, repaired, pick, hidden bool) {
	t.Helper()

	bad := map[string]any{"id": "b", "disabled": repaired}
	good := map[string]any{"id": "g", "disabled": false}
	group := []any{bad, good}

	splat, flattened := group, group
	if pick {
		splat = []any{bad, good, good}
		flattened = []any{good, bad, good}
	}

	checkOutput(t, plan, "splat", splat)
	checkOutput(t, plan, "group", group)
	checkOutput(t, plan, "flattened", flattened)
	checkOutput(t, plan, "first", flattened[0])
	checkOutput(t, plan, "wrapped_groups", flattened)
	checkOutput(t, plan, "wrapped_first", flattened[0])

	setRows := group
	if pick {
		setRows = []any{good, bad}
	}

	checkOutput(t, plan, "set_fields", setRows)
	checkOutput(t, plan, "set_first", setRows[0])
	checkOutput(t, plan, "selected", bad)
	checkOutput(t, plan, "failed_required_row", false)
	checkOutput(t, plan, "excluded_failure", true)
	checkOutput(t, plan, "failed_arm", []any{bad})
	checkOutput(t, plan, "caught_selected", true)
	checkOutput(t, plan, "multiple_matches", !hidden)
	checkOutput(t, plan, "finite_selection", map[string]any{"id": "b", "disabled": repaired && hidden})

	var chosen any
	if hidden {
		chosen = bad
	}

	checkOutput(t, plan, "optional_selection", chosen)
	checkOutput(t, plan, "finite_optional", chosen)

	optional := []any{good}
	nullable := []any{}

	if hidden {
		optional = append(optional, bad)
		nullable = []any{bad}
	}

	for _, name := range []string{"optional_group", "optional_splat", "optional_flattened", "wrapped_optional"} {
		checkOutput(t, plan, name, optional)
	}

	checkOutput(t, plan, "nullable", nullable)
	checkOutput(t, plan, "failed_projection", !hidden)
}
