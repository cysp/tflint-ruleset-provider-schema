//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testProtectedProvider(t *testing.T) {
	t.Helper()

	root := fixture(t, filepath.Join("contentful", "protected_provider"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	path := filepath.Join(root, "main.tf")
	authored := string(read(t, path))
	galleryFixed := strings.Replace(authored, statusTypo, "disabled", 1)

	for _, variant := range []struct {
		name, text        string
		disabled, omitted bool
	}{
		{"authored", authored, false, false},
		{"gallery repaired", galleryFixed, true, false},
		{"optional repaired", strings.Replace(galleryFixed, galleryTypo, "omitted", 1), true, true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			write(t, path, []byte(variant.text))

			var want []finding
			if !variant.disabled {
				want = []finding{{"protected_provider/main.tf:32,12-35,5", `"` + statusTypo + `". Did you mean "disabled"?`}}
			}

			for _, pick := range []bool{false, true} {
				t.Setenv("TF_VAR_pick", strconv.FormatBool(pick))
				checkLint(t, root, want)

				flags := map[string]any{
					"title":   map[string]any{"disabled": false, "omitted": false},
					"gallery": map[string]any{"disabled": variant.disabled, "omitted": false},
				}
				if pick {
					flags["optional"] = map[string]any{"disabled": false, "omitted": variant.omitted}
				}

				checkOutput(t, terraformPlan(t, root), "flags", flags)
			}
		})
	}
}
