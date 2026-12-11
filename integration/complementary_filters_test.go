//go:build integration

package integration_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func testComplementaryFilters(t *testing.T) {
	t.Helper()

	root := fixture(t, filepath.Join("contentful", "complementary_filters"))

	const lock = ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	config := filepath.Join(root, ".tflint.hcl")
	managed := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	for _, repaired := range []bool{false, true} {
		if repaired {
			path := filepath.Join(root, "main.tf")
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, binding := range []struct {
			pick, nullable string
			hidden         bool
		}{
			{"", "", false},
			{"", "", true},
			{"false", "false", false},
			{"true", "true", true},
			{"false", "null", true},
		} {
			t.Run("pick="+binding.pick+"/nullable="+binding.nullable+"/hidden="+strconv.FormatBool(binding.hidden), func(t *testing.T) {
				args := "hidden = " + strconv.FormatBool(binding.hidden) + "\n"
				if binding.pick != "" {
					args += "pick = " + binding.pick + "\nnullable = " + binding.nullable + "\n"
				}

				write(t, filepath.Join(root, "choices.auto.tfvars"), []byte(args))

				resource, outputs := filterFindings(repaired, binding.pick, binding.nullable)

				write(t, config, managed)
				t.Run("managed", func(t *testing.T) { checkLint(t, root, resource) })
				write(t, config, declared)
				t.Run("declared", func(t *testing.T) {
					checkFindings(t, root, conversionRule, "warning", "The declared object type", outputs)
				})

				if binding.pick != "" {
					plan := terraformPlan(t, root)
					bad := map[string]any{"id": "m", "name": "Main", "type": "Symbol", "localized": false, "required": false, "disabled": repaired}
					good := map[string]any{"id": "z", "name": "Other", "type": "Symbol", "localized": false, "required": false, "disabled": true}

					checkOutput(t, plan, "managed", []any{repaired})
					checkOutput(t, plan, "selected", []any{bad})
					checkOutput(t, plan, "by_position", bad)
					order := []any{good, bad}
					ids := []any{[]any{"z", true}, []any{"m", repaired}}
					copies := []any{bad}

					sole := bad
					if binding.pick == "true" {
						order = []any{bad, good}
						ids = []any{[]any{"m", repaired}, []any{"z", true}}

						copies = append(copies, bad)
						sole = good
					}

					checkOutput(t, plan, "managed_order", ids)
					checkOutput(t, plan, "moved", order)
					checkOutput(t, plan, "first", order[0])
					checkOutput(t, plan, "copies", copies)
					checkOutput(t, plan, "sole_copy", sole)
					checkOutput(t, plan, "caught", binding.nullable != "null")
					checkOutput(t, plan, "caught_order", binding.nullable != "null")
					checkOutput(t, plan, "incompatible", binding.pick == "false")

					byKey := []any{}
					if binding.nullable != "null" {
						byKey = append(byKey, bad)
					}

					checkOutput(t, plan, "nullable_match", byKey)
					checkOutput(t, plan, "independent", byKey)

					selectedRow := func(chosen bool) []any {
						if chosen {
							return []any{bad}
						}

						return []any{good}
					}
					checkOutput(t, plan, "different", selectedRow(binding.pick == "true"))
					checkOutput(t, plan, "protected", selectedRow(binding.hidden))
				}
			})
		}
	}
}

func filterFindings(repaired bool, pick, nullable string) ([]finding, []finding) {
	if repaired {
		return nil, nil
	}

	const (
		path = "complementary_filters/main.tf:"
		hint = `"` + statusTypo + `". Did you mean "disabled"?`
	)

	outputs := []finding{{path + "43,11-25", hint}, {path + "48,11-79", hint}, {path + "97,11-25", hint}, {path + "107,11-23", hint}}

	switch pick {
	case "true":
		outputs = append(outputs, finding{path + "53,96-99", hint}, finding{path + "102,11-28", hint})
	case "false":
		outputs = append(outputs, finding{path + "112,11-43", hint}, finding{path + "127,7-10", hint})
	}

	if nullable == "true" || nullable == "false" {
		outputs = append(outputs, finding{path + "57,117-120", hint}, finding{path + "68,60-69", hint}, finding{path + "73,37-46", hint}, finding{path + "120,7-10", hint})
	}

	return []finding{{path + "36,21-35", hint}, {path + "90,21-35", hint}}, outputs
}

func testFilterLocals(t *testing.T) {
	t.Helper()
	root := fixture(t, "filter_locals")
	enableConversions(t, root, "")

	path := filepath.Join(root, "main.tf")

	for _, repaired := range []bool{false, true} {
		if repaired {
			write(t, path, []byte(strings.ReplaceAll(string(read(t, path)), statusTypo, "disabled")))
		}

		for _, pick := range []string{"", "true", "false", "null"} {
			vars := ""
			if pick != "" {
				vars = "pick = " + pick
			}

			write(t, filepath.Join(root, "binding.auto.tfvars"), []byte(vars))

			want := filterLocalFindings(pick, repaired)

			checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

			switch pick {
			case "null":
				// The hoisted negation is a module dependency outside the caught call.
				out := run(t, root, 1, "terraform", "plan", "-input=false", "-refresh=false", "-json")
				if !strings.Contains(string(out), "argument must not be null") {
					t.Fatalf("expected the null negation to fail: %s", out)
				}
			case "true", "false":
				plan := terraformPlan(t, root)

				rows := []any{map[string]any{"disabled": repaired}}
				for _, output := range []string{"inline", "hoisted_guard", "hoisted_rows"} {
					checkOutput(t, plan, output, rows)
				}

				optional := []any{}
				if pick == "true" {
					optional = rows
				}

				checkOutput(t, plan, "captured", map[string]any{"required": rows, "shadowed": rows, "optional": optional})
				checkOutput(t, plan, "shadow", []any{rows})
				checkOutput(t, plan, "caught", true)
			}
		}
	}

	// A cyclic dependency is missing evidence, including when a public
	// Boolean has already been encountered while building the context.
	write(t, filepath.Join(root, "binding.auto.tfvars"), nil)
	write(t, path, []byte(`variable "pick" { type=bool }
locals {
  a=local.b
  b=local.a
}
output "value" {
  type=list(object({disabled=optional(bool,false)}))
  value=[for k in [var.pick,!var.pick,local.a] : {surplus=true} if k]
}
`))
	checkFindings(t, root, conversionRule, "warning", "The declared object type", nil)
}

func filterLocalFindings(pick string, repaired bool) []finding {
	if repaired || pick == "null" {
		return nil
	}

	const (
		path = "filter_locals/main.tf:"
		hint = `"` + statusTypo + `". Did you mean "disabled"?`
	)

	want := []finding{
		{path + "14,97-100", hint},
		{path + "19,97-100", hint},
		{path + "24,34-37", hint},
		{path + "39,16-115", hint},
		{path + "40,16-115", hint},
	}
	if pick == "" {
		return append(want, finding{path + "29,29-66", hint})
	}

	if pick == "true" {
		want = append(want, finding{path + "41,16-111", hint})
	}

	return append(want, finding{path + "29,52-55", hint}, finding{path + "33,46-49", hint})
}
