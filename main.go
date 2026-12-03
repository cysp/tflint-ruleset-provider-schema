package main

import (
	"github.com/terraform-linters/tflint-plugin-sdk/plugin"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

var version = "0.0.0-dev"

func main() {
	plugin.Serve(&plugin.ServeOpts{RuleSet: &tflint.BuiltinRuleSet{
		Name:    "provider-schema",
		Version: version,
		Rules:   []tflint.Rule{&discardedAttributeRule{}, &declaredTypeRule{}},
	}})
}
