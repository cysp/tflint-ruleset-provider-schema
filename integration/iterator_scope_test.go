//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testIteration(t *testing.T, root string) {
	t.Helper()

	dynamic := finding{"iteration/main.tf:8,70-82", `"iterator_extra".`}
	generated := finding{"iteration/generated.tf:15,7-27", `"filed". Did you mean "field"?`}

	for _, choice := range []string{"1", "other"} {
		t.Run("typo "+choice, func(t *testing.T) {
			t.Setenv("TF_VAR_choice", choice)
			checkLint(t, root, []finding{
				dynamic,
				generated,
				{"iteration/comprehension.tf:14,54-67", `"decoded_extra".`},
				{"iteration/comprehension.tf:20,5-19", `"filtered_extra".`},
			})
		})
	}

	t.Run("empty", func(t *testing.T) {
		t.Setenv("TF_VAR_inputs", `{"excluded":"[]"}`)
		checkLint(t, root, []finding{dynamic, generated})
	})
	t.Run("corrected", func(t *testing.T) {
		fix := strings.NewReplacer("iterator_extra", "field", "decoded_extra", "field", "filtered_extra", "field", `discard = "filed"`, `discard = "field"`)

		for _, name := range []string{"main.tf", "comprehension.tf", "generated.tf"} {
			path := filepath.Join(root, name)
			write(t, path, []byte(fix.Replace(string(read(t, path)))))
		}

		checkLint(t, root, nil)
	})
}

func testIteratorScope(t *testing.T, root string) {
	t.Helper()

	path := filepath.Join(root, "main.tf")
	source := string(read(t, path))
	shadowed := finding{"iterator-scope/main.tf:12,25-48", `"filed". Did you mean "field"?`}

	t.Run("shadowed module local", func(t *testing.T) {
		checkLint(t, root, []finding{shadowed})
	})
	t.Run("renamed unused module local", func(t *testing.T) {
		write(t, path, []byte(strings.Replace(source, "value    = uuid()", "other    = uuid()", 1)))
		checkLint(t, root, []finding{shadowed})
	})
	t.Run("known module dependency", func(t *testing.T) {
		write(t, path, []byte(strings.Replace(source, `startswith(uuid(), "a")`, "true", 1)))
		checkLint(t, root, []finding{shadowed, {"iterator-scope/main.tf:22,25-73", `"filed". Did you mean "field"?`}})
	})
}
