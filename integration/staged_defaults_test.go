//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testStagedDefaults(t *testing.T) {
	t.Helper()

	root := fixture(t, "staged_defaults")
	enableConversions(t, root, "")

	// Four source elements become two set members. The nested names survive,
	// and the second source element receives its top-level "dropped" by default.
	want := []finding{
		{"staged_defaults/main.tf:9,19-26", `"dropped".`},
		{"staged_defaults/main.tf:11,19-26", `"dropped".`},
		{"staged_defaults/main.tf:12,19-26", `"dropped".`},
	}
	settings := map[string]any{}

	for _, corrected := range []bool{false, true} {
		if corrected {
			path := filepath.Join(root, "override.tf")
			original := string(read(t, path))
			write(t, path, []byte(strings.Replace(original, "name   = string", "name = string\n    dropped = optional(bool, false)", 1)))

			want = nil
		}

		for name, dropped := range map[string]bool{"a": false, "z": true} {
			item := map[string]any{"name": name, "nested": map[string]any{"dropped": dropped}}
			if corrected {
				item["dropped"] = dropped
			}

			settings[name] = item
		}

		checkFindings(t, root, conversionRule, "warning", "The declared object type", want)
		checkOutput(t, terraformPlan(t, root), "settings", settings)
	}
}
