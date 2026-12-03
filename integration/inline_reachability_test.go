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
	}

	for _, corrected := range []bool{false, true} {
		if corrected {
			path := filepath.Join(root, "main.tf")
			fix := strings.NewReplacer(galleryTypo, "omitted", "indx", "index", "selectd", "selected")
			write(t, path, []byte(fix.Replace(string(read(t, path)))))

			want = nil
		}

		for _, pick := range []bool{false, true} {
			t.Setenv("TF_VAR_pick", strconv.FormatBool(pick))
			checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

			plan := terraformPlan(t, root)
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
