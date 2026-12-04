//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
)

func testFiniteSetExpressions(t *testing.T) {
	t.Helper()

	root := fixture(t, filepath.Join("contentful", "finite_sets"))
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

		for _, pick := range []string{"unset", "false", "true"} {
			t.Run("repaired="+strconv.FormatBool(repaired)+"/"+pick, func(t *testing.T) {
				if pick != "unset" {
					t.Setenv("TF_VAR_pick", pick)
				}

				var managed, outputs []finding
				if !repaired {
					managed, outputs = finiteSetFindings(pick)
				}

				write(t, config, provider)
				t.Run("provider", func(t *testing.T) { checkLint(t, root, managed) })
				write(t, config, declared)
				t.Run("outputs", func(t *testing.T) {
					checkFindings(t, root, conversionRule, "warning", "The declared object type", outputs)
				})

				if pick != "unset" {
					checkFiniteSetPlan(t, terraformPlan(t, root), pick == "true", repaired)
				}
			})
		}
	}
}

func finiteSetFindings(pick string) ([]finding, []finding) {
	const (
		file = "finite_sets/main.tf:"
		hint = `"` + statusTypo + `". Did you mean "disabled"?`
	)

	spans := []string{
		"197,56-65", "198,57-66", // nested reductions
		"189,84-93", "190,83-92", "173,73-82", "176,39-48", "133,75-84", "134,66-75", "137,79-88", "138,74-83", // guaranteed public predicates
		"38,11-25", "42,11-23", "46,11-24", // expanded, converted and positional operands
		"50,11-24", "54,11-23", // membership and length
		"60,51-60", "63,42-51", "101,43-52", "102,43-52", "103,55-64", "122,97-106", // public bounds
	}
	managed := "93,69-72"

	if pick == "unset" {
		managed = "93,21-74"

		spans = append(spans, "120,20-96", "121,20-89")
	} else {
		spans = append(spans, "120,81-95", "121,74-88")
	}

	switch pick {
	case "false":
		spans = append(spans, "199,87-96", "64,43-52", "76,33-42", "108,102-116", "174,77-86", "175,97-106", "183,77-86", "136,61-70", "150,11-107")
	case "true":
		spans = append(spans, "61,45-54", "62,42-51", "127,81-95", "135,61-70")
	}

	outputs := make([]finding, 0, len(spans))
	for _, span := range spans {
		outputs = append(outputs, finding{file + span, hint})
	}

	return []finding{{file + managed, hint}, {file + "160,67-70", hint}}, outputs
}

func checkFiniteSetPlan(t *testing.T, plan tfjson.Plan, pick, repaired bool) {
	t.Helper()

	bad := map[string]any{"id": "m", "disabled": repaired}
	good := map[string]any{"id": "z", "disabled": true}
	required := []any{bad}
	rows := required
	flags := []any{[]any{"m", strconv.FormatBool(repaired)}}
	optional, first := good, bad
	privateRows := []any{bad, good}

	if pick {
		rows = []any{bad, good}

		flags = append(flags, []any{"z", "true"})
		optional, first = bad, good
		privateRows = []any{good}
	}

	for _, name := range []string{"expanded", "inline", "control"} {
		checkOutput(t, plan, name, rows)
	}

	checkOutput(t, plan, "members", required)
	checkOutput(t, plan, "length", required)
	checkOutput(t, plan, "predicates", map[string]any{"absent": bad, "optional": optional, "optional_n": optional, "upper": bad, "exact": first})
	checkOutput(t, plan, "bounds", map[string]any{"minimum": bad, "maximum": bad, "impossible": bad})
	checkOutput(t, plan, "other_operations", map[string]any{"intersection": required, "subtraction": required, "empty": required})
	checkOutput(t, plan, "private", optional)
	checkOutput(t, plan, "protected_operand", privateRows)
	checkOutput(t, plan, "optional_first", first)
	checkOutput(t, plan, "incompatible", false)
	checkOutput(t, plan, "nullable_operand", !pick)
	checkOutput(t, plan, "optional_arity", pick)
	checkOutput(t, plan, "managed", flags)
	checkOutput(t, plan, "quantified", map[string]any{"required": bad, "excluded": bad, "optional": optional, "possible": first, "none": bad, "negative": bad})
	checkOutput(t, plan, "quantified_private", optional)
	checkOutput(t, plan, "caught_bool", first)
	checkOutput(t, plan, "position_guards", map[string]any{"key": bad, "index": first, "inner": first, "alias": bad})
	checkOutput(t, plan, "decisive_mark", bad)
	checkOutput(t, plan, "composed_reductions", map[string]any{"joined": bad, "nested": bad, "first": first})
	checkOutput(t, plan, "null_members", map[string]any{"any": bad, "all": bad})
	checkOutput(t, plan, "quantified_managed", []any{[]any{"m", strconv.FormatBool(repaired)}})
}
