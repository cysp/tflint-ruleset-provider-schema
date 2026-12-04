//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func testSharedFallbacks(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "shared_fallbacks"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")
	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	for _, repaired := range []bool{false, true} {
		if repaired {
			source := filepath.Join(root, "main.tf")
			write(t, source, []byte(strings.ReplaceAll(string(read(t, source)), statusTypo, "disabled")))
		}

		for _, pick := range []string{"unset", "true", "false"} {
			t.Run(pick, func(t *testing.T) {
				if pick != "unset" {
					t.Setenv("TF_VAR_pick", pick)
					t.Setenv("TF_VAR_private_pick", pick)
				}

				want, resource := sharedFallbackFindings(pick, repaired)

				write(t, config, provider)
				checkLint(t, root, resource)
				write(t, config, declared)
				checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

				if pick == "unset" {
					return
				}

				plan := terraformPlan(t, root)
				checkOutput(t, plan, "provider_flag", repaired)
				checkOutput(t, plan, "failed", pick == "true")

				field := func(disabled bool) any {
					return map[string]any{"disabled": disabled, "id": "a", "name": "A", "type": "Symbol", "required": false, "localized": false}
				}
				bad, choice := field(repaired), field(repaired || pick == "false")
				checkOutput(t, plan, "public_lookup", []any{bad, bad})
				checkOutput(t, plan, "lookup_can_fail", pick == "true")
				checkOutput(t, plan, "list", []any{bad})
				checkOutput(t, plan, "shared", []any{bad, bad})
				checkOutput(t, plan, "mixed", []any{choice, choice, choice})
				checkOutput(t, plan, "private", []any{bad, bad, choice, choice})
			})
		}
	}
}

func sharedFallbackFindings(pick string, repaired bool) ([]finding, []finding) {
	if repaired {
		return nil, nil
	}

	const hint = `"` + statusTypo + `". Did you mean "disabled"?`

	spans := []string{"46,5-43", "47,5-46", "53,11-65", "69,5-50", "70,5-53", "87,5-57", "88,5-77"}
	if pick == "true" {
		spans = append(spans, "59,5-44", "60,5-47", "61,5-65")
	}

	var declared []finding
	for _, span := range spans {
		declared = append(declared, finding{"shared_fallbacks/main.tf:" + span, hint})
	}

	return declared, []finding{{"shared_fallbacks/main.tf:38,21-75", hint}}
}
