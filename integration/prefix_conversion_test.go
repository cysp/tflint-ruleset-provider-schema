//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testPrefixConversion(t *testing.T) {
	t.Helper()
	root := fixture(t, "prefix_conversion")
	enableConversions(t, root, "")
	path := filepath.Join(root, "main.tf")

	const message = `"` + statusTypo + `". Did you mean "disabled"?`

	for _, repaired := range []bool{false, true} {
		want := []finding{{"prefix_conversion/main.tf:28,19-59", message}}

		if repaired {
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))

			want = nil
		}

		t.Run("unbound", func(t *testing.T) {
			checkFindings(t, root, conversionRule, "warning", "The declared object type", want)
		})

		for _, pick := range []string{"true", "false"} {
			for _, text := range []string{"true", "invalid"} {
				t.Run(pick+"/"+text, func(t *testing.T) {
					t.Setenv("TF_VAR_pick", pick)
					t.Setenv("TF_VAR_text", text)
					checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

					plan := terraformPlan(t, root)
					checkOutput(t, plan, "converted", text == "true")
					checkOutput(t, plan, "filtered", text == "true")
					checkOutput(t, plan, "public", repaired)
				})
			}
		}
	}
}
