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

const galleryTypo = "ommitted" //nolint:misspell // The authored key from the gallery fixture.

func testProviderIteratorValues(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "iterators"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false")

	for _, corrected := range []bool{false, true} {
		var want []finding

		if corrected {
			for _, name := range []string{"main.tf", "escaped.tf"} {
				path := filepath.Join(root, name)
				write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), galleryTypo, "omitted")))
			}
		} else {
			message := `"` + galleryTypo + `". Did you mean "omitted"?`
			want = []finding{{"iterators/main.tf:26,12-29,11", message}, {"iterators/main.tf:43,21-96", message}, {"iterators/escaped.tf:17,14-113", message}}
		}

		instances := map[string]any{"article": corrected, "author": true}
		plan := terraformPlan(t, root)
		checkOutput(t, plan, "escaped", map[string]any{"a": true, "b": corrected})
		checkOutput(t, plan, "omitted", map[string]any{"concat": instances, "selected": instances})
		checkLint(t, root, want)
	}
}
