//go:build integration

package integration_test

import (
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testDeferredCollections(t *testing.T) {
	t.Helper()
	root := fixture(t, "deferred_collections")
	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)
	path := filepath.Join(root, "main.tf")
	source := string(read(t, path))

	const lock = ".terraform.lock.hcl"

	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	for _, nonce := range []string{"uuid()", `"0"`, `"f"`} {
		for _, repair := range []struct {
			name              string
			disabled, omitted bool
		}{{"original", false, false}, {"row repaired", true, false}, {"sibling repaired", false, true}, {"both repaired", true, true}} {
			t.Run(nonce+"/"+repair.name, func(t *testing.T) {
				text := strings.Replace(source, "uuid()", nonce, 1)
				if repair.disabled {
					text = strings.ReplaceAll(text, statusTypo, "disabled")
				}

				if repair.omitted {
					text = strings.ReplaceAll(text, galleryTypo, "omitted")
				}

				write(t, path, []byte(text))
				// Both private choices are reached in concrete plans. The
				// diagnostic on the public sibling is independent of either.
				hidden := nonce != `"f"`
				t.Setenv("TF_VAR_hidden", strconv.FormatBool(hidden))

				managed, typed := deferredFindings(nonce, repair.disabled, repair.omitted)

				write(t, config, provider)
				checkLint(t, root, managed)
				write(t, config, declared)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", typed)

				if nonce == "uuid()" && repair.name == "original" {
					t.Setenv("TF_VAR_hidden", "false")
					checkFindings(t, root, conversionRule, "warning", "The declared object type", typed)
				}

				checkDeferredPlan(t, terraformPlan(t, root), nonce, repair.disabled, repair.omitted)
			})
		}
	}
}

func deferredFindings(nonce string, disabled, omitted bool) ([]finding, []finding) {
	const (
		path  = "deferred_collections/main.tf:"
		row   = `"` + statusTypo + `". Did you mean "disabled"?`
		fixed = `"` + galleryTypo + `". Did you mean "omitted"?`
	)

	var managed, typed []finding

	if !disabled {
		span := "20,6-15" // winning merge argument
		if nonce == "uuid()" {
			span = "18,12-20,17" // the common row of the comprehension
		}

		managed = []finding{{"deferred_collections/managed.tf:" + span, row}}
		typed = append(typed, finding{path + "14,11-23", row}, finding{path + "26,12-21", row}, finding{path + "29,19-31", row})

		if nonce == `"0"` {
			typed = append(typed, finding{path + "18,11-25", row})
		}
	}

	if !omitted {
		typed = append(typed, finding{path + "22,21-32", fixed}, finding{path + "32,29-40", fixed})
	}

	return managed, typed
}

func checkDeferredPlan(t *testing.T, plan tfjson.Plan, nonce string, disabled, omitted bool) {
	t.Helper()

	row := map[string]any{"disabled": disabled}
	rows := []any{row}
	fixed := map[string]any{"omitted": omitted}

	checkOutput(t, plan, "direct", rows)

	if change := plan.OutputChanges["deferred_keys"]; change == nil || change.AfterUnknown != true {
		t.Errorf("expected Terraform to defer both attribute names, got %+v", change)
	}

	if nonce == "uuid()" {
		for _, name := range []string{"common", "explicit", "optional", "managed_flags", "private", "invalid", "invalid_collection"} {
			if change := plan.OutputChanges[name]; change == nil || change.AfterUnknown != true {
				t.Errorf("planned %s = %+v, want deferred", name, change)
			}
		}

		for _, name := range []string{"wide", "staged"} {
			want := map[string]any{"fixed": fixed}
			unknown := map[string]any{"fixed": map[string]any{}, "rest": true}

			if change := plan.OutputChanges[name]; change == nil || !reflect.DeepEqual(change.After, want) || !reflect.DeepEqual(change.AfterUnknown, unknown) {
				t.Errorf("planned %s = %+v, want public fixed and deferred rest", name, change)
			}
		}

		return
	}

	optional, rest := []any{}, []any{}
	if nonce == `"0"` {
		optional, rest = rows, []any{map[string]any{"disabled": false}}
	}

	checkOutput(t, plan, "common", rows)
	checkOutput(t, plan, "explicit", rows)
	checkOutput(t, plan, "managed_flags", []any{disabled})
	checkOutput(t, plan, "optional", optional)
	checkOutput(t, plan, "private", optional)
	checkOutput(t, plan, "invalid", false)
	checkOutput(t, plan, "invalid_collection", false)

	for _, name := range []string{"wide", "staged"} {
		checkOutput(t, plan, name, map[string]any{"fixed": fixed, "rest": rest})
	}
}
