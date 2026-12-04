//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testRecoveredSiblings(t *testing.T) {
	t.Helper()
	root := fixture(t, "recovered_siblings")
	enableConversions(t, root, "")
	path := filepath.Join(root, "main.tf")

	source := string(read(t, path))
	for _, repair := range []struct {
		name              string
		disabled, omitted bool
	}{{"original", false, false}, {"fixed row", true, false}, {"first row", false, true}, {"both", true, true}} {
		text := source
		if repair.disabled {
			text = strings.ReplaceAll(text, statusTypo, "disabled")
		}

		if repair.omitted {
			text = strings.ReplaceAll(text, galleryTypo, "omitted")
		}

		write(t, path, []byte(text))

		for _, binding := range []string{"", "null", "false", "true"} {
			t.Run(repair.name+"/"+binding, func(t *testing.T) {
				vars := ""
				if binding != "" {
					vars = "q = " + binding
				}

				write(t, filepath.Join(root, "input.auto.tfvars"), []byte(vars))

				want := siblingFindings(binding, repair.disabled, repair.omitted)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				if binding == "" {
					return
				}

				plan := terraformPlan(t, root)
				fixed := map[string]any{"id": "keep-fixed", "disabled": repair.disabled, "omitted": true}
				first := map[string]any{"id": "keep-unstable", "disabled": true, "omitted": repair.omitted}

				filtered := []any{first, fixed}
				tail := fixed

				if binding == "null" {
					first = map[string]any{"id": "skip", "disabled": true, "omitted": true}
					filtered = []any{fixed}
					tail = first
				}

				checkOutput(t, plan, "filtered", filtered)
				checkOutput(t, plan, "filtered_group", filtered)

				other := map[string]any{"id": "skip", "disabled": true, "omitted": true}
				prefix := []any{}
				byName, ambiguous := []any{fixed}, []any{}

				if binding != "null" {
					prefix = append(prefix, other)
					byName = append(byName, first)
					ambiguous = []any{map[string]any{"disabled": repair.disabled}}
				}

				checkOutput(t, plan, "filtered_map", byName)
				checkOutput(t, plan, "ambiguous", ambiguous)
				checkOutput(t, plan, "subset", []any{fixed})
				checkOutput(t, plan, "stable_group", fixed)
				checkOutput(t, plan, "tail", fixed)

				checkOutput(t, plan, "changing_tail", tail)
				checkOutput(t, plan, "complete_required", append(prefix, fixed))
				checkOutput(t, plan, "complete_optional", append(prefix, tail))

				for _, output := range []string{"by_name", "group", "first_list"} {
					checkOutput(t, plan, output, first)
				}
			})
		}
	}
}

func siblingFindings(binding string, disabled, omitted bool) []finding {
	const (
		path  = "recovered_siblings/main.tf:"
		fixed = `"` + statusTypo + `". Did you mean "disabled"?`
		first = `"` + galleryTypo + `". Did you mean "omitted"?`
	)

	var result []finding

	if !disabled {
		filtered, subset, group := "12,36-39", "16,36-39", "36,46-49"
		if binding == "" {
			filtered, subset, group = "12,11-70", "16,11-82", "36,11-84"
		}

		result = append(result, finding{path + filtered, fixed}, finding{path + subset, fixed}, finding{path + "28,11-74", fixed}, finding{path + group, fixed}, finding{path + "40,11-90", fixed}, finding{path + "52,11-39", fixed})
		if binding != "" && binding != "null" {
			result = append(result, finding{path + "44,62-70", fixed}, finding{path + "56,11-39", fixed})
		}
	}

	if !omitted && binding != "" && binding != "null" {
		for _, span := range []string{"12,36-39", "20,45-48", "24,11-60", "32,11-56", "36,46-49", "40,11-90"} {
			result = append(result, finding{path + span, first})
		}
	}

	if !disabled {
		result = append(result, finding{path + "60,11-30", fixed})
		if binding == "true" || binding == "false" {
			result = append(result, finding{path + "64,11-30", fixed})
		}
	}

	return result
}
