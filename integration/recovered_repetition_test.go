//go:build integration

package integration_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func testRecoveredRepetition(t *testing.T) {
	t.Helper()

	root := fixture(t, filepath.Join("contentful", "recovered_repetition"))

	const lock = ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	config := filepath.Join(root, ".tflint.hcl")
	managed := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	mainFile := filepath.Join(root, "main.tf")
	original := read(t, mainFile)

	for _, repaired := range []bool{false, true} {
		if repaired {
			write(t, mainFile, []byte(strings.ReplaceAll(string(original), statusTypo, "disabled")))
		}

		for _, binding := range []string{"unset", "null", "false", "true"} {
			t.Run(fmt.Sprintf("%s/repaired=%t", binding, repaired), func(t *testing.T) {
				input := ""
				if binding != "unset" {
					input = "q = " + binding
				}

				write(t, filepath.Join(root, "input.auto.tfvars"), []byte(input))

				resource, module := repetitionFindings(binding, repaired)

				write(t, config, managed)
				checkLint(t, root, resource)
				write(t, config, declared)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", module)

				if binding != "unset" {
					plan := terraformPlan(t, root)
					bad, anchor := []any{"bad", repaired}, []any{"anchor", true}
					row := []any{bad}
					suffix := []any{anchor, bad}

					// Count, map, count prefix, fixed key, both predicates and count suffix.
					want := []any{row, row, []any{bad, anchor}, []any{anchor, bad}, row, row, suffix}
					if binding == "null" {
						suffix = []any{anchor}
						want = []any{[]any{}, []any{}, row, row, row, []any{[]any{"ok", true}}, suffix}
					}

					checkOutput(t, plan, "managed", want)
					checkOutput(t, plan, "declared", want)
					checkOutput(t, plan, "string_suffix", suffix)
				}
			})
		}
	}

	t.Run("CRLF is one grapheme", func(t *testing.T) {
		path := filepath.Join(root, "modules.tf")
		moduleSource := read(t, path)
		vars := filepath.Join(root, "input.auto.tfvars")
		_, module := repetitionFindings("unset", false)

		t.Cleanup(func() { write(t, path, moduleSource) })
		write(t, path, []byte(strings.ReplaceAll(string(moduleSource), "🇦🇺", `\r\n`)))
		write(t, mainFile, original)
		write(t, vars, nil)
		write(t, config, declared)
		checkFindings(t, root, conversionRule, "warning", "The declared object type", module)
		write(t, vars, []byte("q = null"))
		checkOutput(t, terraformPlan(t, root), "string_suffix", []any{[]any{"anchor", true}})
	})

	t.Run("cross-variable validation", func(t *testing.T) {
		write(t, mainFile, append(original, []byte(`
variable "policy" {
  type    = bool
  default = true
  validation {
    condition     = var.policy && var.q != null
    error_message = "The repetition input must be non-null."
  }
}
`)...))

		vars := filepath.Join(root, "input.auto.tfvars")
		write(t, vars, nil)

		// Both permitted q values create the counted and keyed declarations.
		resource, module := repetitionFindings("true", false)

		write(t, config, managed)
		checkLint(t, root, resource)
		write(t, config, declared)
		checkFindings(t, root, conversionRule, "warning", "The declared object type", module)

		write(t, vars, []byte("q = null"))

		out := run(t, root, 1, "terraform", "plan", "-input=false", "-refresh=false", "-json")
		if !strings.Contains(string(out), "The repetition input must be non-null.") {
			t.Fatalf("expected the policy validation to reject null: %s", out)
		}
	})
}

func repetitionFindings(binding string, repaired bool) ([]finding, []finding) {
	if repaired {
		return nil, nil
	}

	const (
		field = "recovered_repetition/managed.tf:"
		arg   = "recovered_repetition/modules.tf:"
		hint  = `"` + statusTypo + `". Did you mean "disabled"?`
	)

	resource := []finding{{field + "34,21-110", hint}, {field + "46,21-113", hint}, {field + "58,21-153", hint}}
	module := []finding{{arg + "19,28-37", hint}, {arg + "26,31-40", hint}, {arg + "33,9-63", hint}}

	if binding != "null" {
		// Both host-only predicates retain the released diagnostic and range
		// while unbound. The null plan selects a healthy row in just the second.
		resource = append(resource, finding{field + "70,21-153", hint})
		module = append(module, finding{arg + "40,9-63", hint})
	}

	if binding == "true" || binding == "false" {
		resource = append(resource, finding{field + "10,54-63", hint}, finding{field + "22,54-63", hint}, finding{field + "96,21-110", hint})
		module = append(module, finding{arg + "5,9-18", hint}, finding{arg + "12,9-18", hint}, finding{arg + "61,28-37", hint}, finding{arg + "68,28-37", hint})
	}

	return resource, module
}
