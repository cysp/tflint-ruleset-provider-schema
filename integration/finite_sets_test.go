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
		"36,11-25", "40,11-23", "44,11-24", // expanded, converted and positional operands

	}
	managed := "65,69-72"

	if pick == "unset" {
		managed = "65,21-74"

		spans = append(spans, "83,20-96", "84,20-89")
	} else {
		spans = append(spans, "83,81-95", "84,74-88")
	}

	switch pick {
	case "false":
		spans = append(spans, "48,33-42", "71,102-116")
	case "true":
		spans = append(spans, "89,81-95")
	}

	outputs := make([]finding, 0, len(spans))
	for _, span := range spans {
		outputs = append(outputs, finding{file + span, hint})
	}

	return []finding{{file + managed, hint}}, outputs
}

func checkFiniteSetPlan(t *testing.T, plan tfjson.Plan, pick, repaired bool) {
	t.Helper()

	bad := map[string]any{"id": "m", "disabled": repaired}
	good := map[string]any{"id": "z", "disabled": true}
	required := []any{bad}
	rows := required
	flags := []any{[]any{"m", strconv.FormatBool(repaired)}}
	first := bad
	privateRows := []any{bad, good}

	if pick {
		rows = []any{bad, good}

		flags = append(flags, []any{"z", "true"})
		first = good
		privateRows = []any{good}
	}

	for _, name := range []string{"expanded", "inline", "control"} {
		checkOutput(t, plan, name, rows)
	}

	checkOutput(t, plan, "other_operations", map[string]any{"intersection": required, "subtraction": required})
	checkOutput(t, plan, "protected_operand", privateRows)
	checkOutput(t, plan, "optional_first", first)
	checkOutput(t, plan, "incompatible", false)
	checkOutput(t, plan, "nullable_operand", !pick)
	checkOutput(t, plan, "optional_arity", pick)
	checkOutput(t, plan, "managed", flags)
}
