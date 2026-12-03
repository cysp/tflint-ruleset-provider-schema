//go:build integration

package integration_test

import "testing"

func testConversionFailures(t *testing.T) {
	t.Helper()

	root := fixture(t, "conversion_failures")
	enableConversions(t, root, "")

	iteration := finding{"conversion_failures/main.tf:22,60-68", `"` + galleryTypo + `". Did you mean "omitted"?`}
	fallback := finding{"conversion_failures/main.tf:18,41-49", iteration.suffix}
	source := finding{"conversion_failures/main.tf:14,25-30", `"extra".`}

	unknown := finding{"conversion_failures/main.tf:61,21-26", source.suffix}
	compatible := finding{"conversion_failures/main.tf:69,21-26", source.suffix}

	for _, items := range []string{"[]", "[true]"} {
		t.Setenv("TF_VAR_items", items)

		want := []finding{iteration, fallback, unknown, compatible}

		var result any = "caught"

		if items == "[true]" {
			want = []finding{iteration, source, unknown, compatible, {"conversion_failures/main.tf:35,25-30", source.suffix}}
			result = map[string]any{"declared": true}
		}

		for _, index := range []string{"0", "1"} {
			t.Setenv("TF_VAR_index", index)
			checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

			plan := terraformPlan(t, root)
			checkOutput(t, plan, "source", result)
			checkOutput(t, plan, "fallback", items == "[true]")
			checkOutput(t, plan, "iterations", []any{false, true})
			checkOutput(t, plan, "private", index == "0")

			for _, name := range []string{"deferred", "host_unknown", "compatible_deferred"} {
				output := plan.OutputChanges[name]
				if output == nil || output.AfterUnknown != true {
					t.Errorf("planned %s = %+v, want an unknown value", name, output)
				}
			}

			checkOutput(t, plan, "mixed", items == "[true]")
			checkOutput(t, plan, "invalid_key", "caught")
			checkOutput(t, plan, "incompatible_deferred", "caught")
			checkOutput(t, plan, "iterator_function", []any{true})
			checkOutput(t, plan, "failed_function", "caught")
			checkOutput(t, plan, "deferred_sibling_of_failed_function", "caught")
			checkOutput(t, plan, "deferred_operand_of_failed_function", "caught")
		}
	}
}
