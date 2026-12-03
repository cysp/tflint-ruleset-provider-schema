//go:build integration

package integration_test

import "testing"

func testConversionFailures(t *testing.T) {
	t.Helper()
	root := fixture(t, "conversion_failures")
	enableConversions(t, root, "")

	for _, items := range []string{"[]", "[true]"} {
		t.Setenv("TF_VAR_items", items)

		want := []finding{{"conversion_failures/main.tf:12,13-18", `"extra".`}}
		if items == "[true]" {
			want = append(want, finding{"conversion_failures/main.tf:7,11-79", `"extra".`})
		}

		checkFindings(t, root, conversionRule, "warning", "The declared object type", want)
		plan := terraformPlan(t, root)
		checkOutput(t, plan, "source", map[string]any{"declared": items == "[true]"})
	}
}
