//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testInlineReachability(t *testing.T) {
	t.Helper()

	root := fixture(t, "inline_reachability")
	enableConversions(t, root, "")

	want := []finding{
		{"inline_reachability/main.tf:8,47-55", `"` + galleryTypo + `". Did you mean "omitted"?`},
		{"inline_reachability/main.tf:17,45-49", `"indx". Did you mean "index"?`},
		{"inline_reachability/main.tf:18,53-60", `"selectd". Did you mean "selected"?`},
		{"inline_reachability/main.tf:34,15-23", `"` + galleryTypo + `". Did you mean "omitted"?`},
		{"inline_reachability/booleans.tf:9,33-37", `"indx". Did you mean "index"?`},
		{"inline_reachability/booleans.tf:10,34-38", `"indx". Did you mean "index"?`},
		{"inline_reachability/booleans.tf:11,32-36", `"indx". Did you mean "index"?`},
		{"inline_reachability/booleans.tf:12,37-41", `"indx". Did you mean "index"?`},
		{"inline_reachability/booleans.tf:13,113-117", `"indx". Did you mean "index"?`},
		{"inline_reachability/booleans.tf:14,25-29", `"indx". Did you mean "index"?`},
		{"inline_reachability/booleans.tf:19,58-62", `"indx". Did you mean "index"?`},
	}

	for _, corrected := range []bool{false, true} {
		if corrected {
			fix := strings.NewReplacer(galleryTypo, "omitted", "indx", "index", "selectd", "selected")

			for _, name := range []string{"main.tf", "booleans.tf"} {
				path := filepath.Join(root, name)
				write(t, path, []byte(fix.Replace(string(read(t, path)))))
			}

			want = nil
		}

		for _, pick := range []bool{false, true} {
			t.Setenv("TF_VAR_pick", strconv.FormatBool(pick))
			checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

			plan := terraformPlan(t, root)
			checkOutput(t, plan, "boolean_guards", map[string]any{
				"off_and": false, "off_or": true, "off_if": false,
				"on_and": corrected, "on_or": corrected, "on_if": corrected,
				"private": pick && corrected, "nested": corrected, "left": false,
			})

			if corrected {
				pending := plan.OutputChanges["pending_guard"]
				if pending == nil || pending.AfterUnknown != true {
					t.Errorf("planned pending_guard = %+v, want unknown", pending)
				}
			} else {
				checkOutput(t, plan, "pending_guard", false)
			}

			checkOutput(t, plan, "filters", []any{corrected})
			checkOutput(t, plan, "sibling", []any{corrected})
			checkOutput(t, plan, "splats", map[string]any{
				"empty": []any{}, "nullable": []any{}, "tuple": []any{corrected}, "object": []any{corrected},
			})

			selection := []any{}
			if pick {
				selection = append(selection, corrected)
			}

			checkOutput(t, plan, "protected", map[string]any{"splat": selection, "filter": selection})
		}
	}
}
