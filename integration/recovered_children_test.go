//go:build integration

package integration_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testRecoveredChildren(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "recovered_children"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")
	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	for _, repaired := range []bool{false, true} {
		if repaired {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, binding := range []string{"", "null", "false", "true"} {
			for _, hidden := range []string{"true", "null"} {
				vars := "hidden = " + hidden + "\n"
				if binding != "" {
					vars += "q = " + binding + "\nonly_json = " + binding + "\ntag = \"fixed-input\"\n"
				}

				write(t, filepath.Join(root, "inputs.auto.tfvars"), []byte(vars))

				want, resource := recoveredChildFindings(binding, repaired)

				write(t, config, provider)
				checkLint(t, root, resource)
				write(t, config, declared)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				if binding != "" {
					checkRecoveredChildPlan(t, root, binding, hidden, repaired)
				}
			}
		}
	}
}

func recoveredChildFindings(binding string, repaired bool) ([]finding, []finding) {
	if repaired {
		return nil, nil
	}

	const (
		hint = `"` + statusTypo + `". Did you mean "disabled"?`
		file = "recovered_children/main.tf:"
	)

	zipRange := "177,5-53"
	if binding == "" {
		zipRange = "177,5-59"
	}

	independent := []finding{
		{file + "64,11-80", hint},
		{file + "79,11-85", hint},
		{file + "103,5-43", hint},
		{file + "104,5-79", hint},
		{file + "154,42-50", hint},
		{file + "174,5-34", hint},
		{file + "175,5-27", hint},
		{file + "176,5-33", hint},
		{file + zipRange, hint},
		{file + "178,30-39", hint},
		{file + "179,39-48", hint},
		{file + "211,15-187", hint},
	}

	if binding != "" {
		independent = append(independent, finding{file + "207,15-87", hint}, finding{file + "209,62-70", hint})
	}

	provider := []finding{{file + "135,11-40", hint}}
	if binding == "" || binding == "null" {
		return independent, provider
	}

	return slices.Concat(independent, []finding{
			{"recovered_children/expressions.tf.json:5,16-81", hint},
			{file + "42,11-39", hint},
			{file + "47,11-49", hint},
			{file + "51,23-51", hint},
			{file + "70,45-50", hint},
			{file + "71,5-22", hint},
			{file + "72,5-37", hint},
			{file + "73,5-30", hint},
			{file + "84,11-59", hint},
			{file + "89,11-63", hint},
			{file + "94,11-70", hint},
			{file + "100,5-31", hint},
			{file + "101,5-37", hint},
			{file + "102,5-39", hint},
			{file + "105,5-60", hint},
			{file + "111,11-47", hint},
			{file + "149,41-49", hint},
			{file + "159,47-55", hint},
			{file + "185,77-86", hint},
			{file + "190,52-106", hint},
			{file + "210,107-115", hint},
			{file + "212,15-210", hint},
		}), slices.Concat(provider, []finding{
			{file + "33,21-44", hint},
			{file + "133,5-31", hint},
			{file + "134,11-47", hint},
		})
}

func checkRecoveredChildPlan(t *testing.T, root, binding, hidden string, repaired bool) {
	t.Helper()
	plan := terraformPlan(t, root)
	row := func(binding string) map[string]any {
		fieldID := "m"
		if binding == "null" {
			fieldID = "z"
		}

		return map[string]any{
			"id": fieldID, "disabled": repaired || binding == "null", "name": "Example", "type": "Symbol", "required": false, "localized": false,
		}
	}
	chosen := row(binding)

	token := "ß"
	if binding == "null" {
		token = "é"
	}

	healthy := map[string]any{"id": "ok", "disabled": true}

	mixed := map[string]any{"id": "bad", "disabled": repaired}
	if binding == "null" {
		mixed = healthy
	}

	checkOutput(t, plan, "unavailable_calls", map[string]any{
		"invalid": healthy, "masked": healthy, "can": healthy, "ascii": healthy, "erased": healthy,
		"varying": mixed,
		"lexical": map[string]any{"id": "bad", "disabled": repaired},
		"mixed":   mixed,
		"usable":  map[string]any{"id": "bad", "disabled": repaired},
		"valid":   map[string]any{"id": token, "disabled": repaired},
	})
	checkOutput(t, plan, "length_guard", map[string]any{"disabled": repaired && binding != "null"})
	checkOutput(t, plan, "can_guard", map[string]any{"disabled": repaired && binding != "null"})
	checkOutput(t, plan, "bounded_length", map[string]any{"disabled": repaired})
	checkOutput(t, plan, "selection_calls", []any{chosen, chosen, chosen, row("true"), row("true"), chosen})
	partial := row("true")
	partial["id"] = "fixed-input"
	fixed := row("true")
	checkOutput(t, plan, "fixed_children", []any{fixed, partial, fixed, fixed, fixed, fixed})
	checkOutput(t, plan, "json_selection", chosen)
	checkOutput(t, plan, "json_without_native_reference", chosen)
	checkOutput(t, plan, "coercion", chosen)
	checkOutput(t, plan, "scoped", []any{chosen, row("null")})
	checkOutput(t, plan, "reversed", chosen)
	checkOutput(t, plan, "loop", chosen)
	checkOutput(t, plan, "caught", true)
	checkOutput(t, plan, "nested_member", chosen)
	checkOutput(t, plan, "unsupported_call", chosen)
	checkOutput(t, plan, "private_element", row(hidden))

	if change := plan.OutputChanges["deferred_element"]; change == nil || change.AfterUnknown != true {
		t.Errorf("expected an apply-time row, got %#v", change)
	}

	checkOutput(t, plan, "protected_choice", row(hidden))

	fieldID := "m"
	if binding == "null" {
		fieldID = "z"
	}

	checkOutput(t, plan, "provider_row", map[string]any{fieldID: chosen["disabled"]})
	checkOutput(t, plan, "managed_element", map[string]any{fieldID: chosen["disabled"], "opaque": chosen["disabled"], "fixed": repaired})
	group := []any{chosen}
	checkOutput(t, plan, "mixed_flatten", group)
	checkOutput(t, plan, "collections", []any{group, group, group, group})

	common := row("true")
	if binding == "null" {
		common["id"] = "x"
	}

	checkOutput(t, plan, "common_key", []any{common})

	optional := []any{}
	if binding != "null" {
		optional = group
	}

	checkOutput(t, plan, "optional_tuple", optional)

	var tag any
	if binding != "null" {
		tag = binding == "true"
	}

	checkOutput(t, plan, "partial", map[string]any{"id": "m", "disabled": repaired, "tag": tag})
}
