//go:build integration

package integration_test

import (
	"path/filepath"
	"strings"
	"testing"
)

const statusTypo = "disbaled" //nolint:misspell // The authored key in the downstream fixture.

func testTryFallback(t *testing.T) {
	t.Helper()
	root := fixture(t, filepath.Join("contentful", "try"))
	lock := ".terraform.lock.hcl"
	write(t, filepath.Join(root, lock), read(t, filepath.Join("..", "testdata", "contentful", lock)))
	run(t, root, 0, "terraform", "init", "-backend=false", "-input=false", "-lockfile=readonly")

	config := filepath.Join(root, ".tflint.hcl")
	provider := read(t, config)
	enableConversions(t, root, "")
	declared := read(t, config)

	path := filepath.Join(root, "main.tf")

	template := string(read(t, path))
	for _, test := range []struct {
		name, operand, privateKey string
		finding, disabled         bool
	}{
		{"missing", `local.visibility["status"]`, "", true, false},
		{"computed index", `local.visibility[lower("STATUS")]`, "", true, false},
		{"literal", `({ title = { disabled = true }, other = sensitive({}) })["status"]`, "", true, false},
		{"public conditional", `(true ? local.visibility : local.visibility)["status"]`, "", true, false},
		{"public conditional other keys", `(true ? local.visibility : merge(local.visibility, { status = { disabled = true } }))["status"]`, "", true, false},
		{"private conditional missing", `(var.private_key == "status" ? merge(local.visibility, { status = { disabled = true } }) : local.visibility)["status"]`, "title", false, false},
		{"private conditional present", `(var.private_key == "status" ? merge(local.visibility, { status = { disabled = true } }) : local.visibility)["status"]`, "status", false, true},
		{"reversal order", `reverse([local.visibility, {}])[0]["title"]`, "", true, false},
		{"reversed", `reverse([local.visibility])[0]["status"]`, "", true, false},
		{"private reversal missing", `reverse([local.private_visibility])[0]["title"]`, "status", false, false},
		{"private reversal present", `reverse([local.private_visibility])[0]["title"]`, "title", false, true},
		{"computed constructor key", `({ (lower("TITLE")) = { disabled = true }, other = sensitive({}) })["status"]`, "", true, false},
		{"expanded merge", `merge([local.visibility, {}]...)["status"]`, "", true, false},
		{"comprehension", `({ for k, v in local.visibility : k => v })["status"]`, "", true, false},
		{"merge", `merge(local.visibility, {})["status"]`, "", true, false},
		{"nested", `[local.visibility][0]["status"]`, "", true, false},
		{"present", `local.visibility[lower("TITLE")]`, "", false, true},
		{"wrapped public failure", `sensitive(local.visibility["status"])`, "", true, false},
		{"wrapped failing member", `({ row = sensitive(local.visibility["status"]) }).row`, "", true, false},
		{"nested wrapped public failure", `sensitive(sensitive(local.visibility["status"]))`, "", true, false},
		{"wrapped private miss", `sensitive(local.visibility[var.private_key])`, "status", false, false},
		{"wrapped private hit", `sensitive(local.visibility[var.private_key])`, "title", false, true},
		{"unknown", `local.visibility[lower(terraform_data.pending.id)]`, "", false, false},
		{"private key missing", `local.visibility[lower(var.private_key)]`, "status", false, false},
		{"private key present", `local.visibility[lower(var.private_key)]`, "title", false, true},
		{"private collection missing", `local.private_visibility[lower("TITLE")]`, "status", false, false},
		{"private collection present", `local.private_visibility[lower("TITLE")]`, "title", false, true},
		{"private constructor missing", `({ (var.private_key) = { disabled = true }, other = sensitive({}) })["status"]`, "title", false, false},
		{"private constructor present", `({ (var.private_key) = { disabled = true }, other = sensitive({}) })["status"]`, "status", false, true},
		{"unknown constructor", `({ (terraform_data.pending.id) = { disabled = true }, other = sensitive({}) })["status"]`, "", false, false},
		{"protected expansion missing", `merge({}, [local.private_visibility]...)["title"]`, "status", false, false},
		{"protected expansion present", `merge({}, [local.private_visibility]...)["title"]`, "title", false, true},
		{"private filter missing", `({ for k, v in local.visibility : k => v if k == var.private_key })["title"]`, "status", false, false},
		{"private filter present", `({ for k, v in local.visibility : k => v if k == var.private_key })["title"]`, "title", false, true},
		{"corrected", `merge(local.visibility, {})["status"]`, "", false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.ReplaceAll(template, `local.visibility["status"]`, test.operand)
			if test.name == "corrected" {
				source = strings.ReplaceAll(source, statusTypo, "disabled")
			}

			if test.privateKey != "" {
				t.Setenv("TF_VAR_private_key", test.privateKey)
			}

			write(t, path, []byte(source))

			plan := terraformPlan(t, root)

			if strings.HasPrefix(test.name, "unknown") {
				for _, name := range []string{"provider_disabled", "declared", "explicit"} {
					output := plan.OutputChanges[name]
					if output == nil || output.AfterUnknown != true {
						t.Errorf("planned %s = %+v, want unknown", name, output)
					}
				}
			} else {
				checkOutput(t, plan, "provider_disabled", test.disabled)
				checkOutput(t, plan, "declared", map[string]any{"disabled": test.disabled})
				checkOutput(t, plan, "explicit", map[string]any{"disabled": test.disabled})
			}

			var providerWant, declaredWant []finding

			if test.finding {
				const message = `"` + statusTypo + `". Did you mean "disabled"?`

				providerWant = []finding{{"try/main.tf:26,12-29,4", message}}
				declaredWant = []finding{{"try/main.tf:39,11-42,4", message}, {"try/main.tf:49,15-23", message}}
			}

			write(t, config, provider)
			t.Run("provider", func(t *testing.T) { checkLint(t, root, providerWant) })
			write(t, config, declared)
			t.Run("declared", func(t *testing.T) {
				checkFindings(t, root, conversionRule, "warning", "The declared object type", declaredWant)
			})
		})
	}
}

func testTryResults(t *testing.T) {
	t.Helper()

	root := fixture(t, "try_results")
	enableConversions(t, root, "")

	const extra = `"extra".`

	for _, declared := range []string{"invalid", "123"} {
		t.Setenv("TF_VAR_declared", declared)

		want := []finding{
			{"try_results/main.tf:20,11-101", extra},
			{"try_results/main.tf:36,15-97", extra},
			{"try_results/main.tf:48,11-67", extra},
			{"try_results/main.tf:71,15-88", extra},
			{"try_results/main.tf:92,11-72", extra},
		}

		var selected float64
		if declared == "123" {
			selected = 123

			want = append(want, finding{"try_results/main.tf:25,27-41", extra})
		}

		for _, private := range []string{"invalid", "true"} {
			t.Setenv("TF_VAR_private_text", private)
			checkFindings(t, root, conversionRule, "warning", "The declared object type", want)

			plan := terraformPlan(t, root)
			checkOutput(t, plan, "unreachable_tail", map[string]any{"flag": true})
			checkOutput(t, plan, "selected", selected)
			checkOutput(t, plan, "common_key", map[string]any{"flag": false})
			checkOutput(t, plan, "fallible_last", private == "true")
			checkOutput(t, plan, "declared_input", map[string]any{"flag": false})
			checkOutput(t, plan, "public_member", map[string]any{"flag": true})

			for _, name := range []string{"private_index", "private_membership", "fallible_sibling"} {
				checkOutput(t, plan, name, map[string]any{"flag": private == "true"})
			}

			checkOutput(t, plan, "private_member", map[string]any{"flag": private == "true"})
			checkOutput(t, plan, "shadowed_input", []any{map[string]any{"flag": private == "true"}})
			checkOutput(t, plan, "private_conversion", private == "true")
			checkOutput(t, plan, "private_string", map[string]any{"declared": private})

			var choice float64
			if private == "true" {
				choice = 123
			}

			checkOutput(t, plan, "one_invalid_choice", choice)
		}
	}
}
