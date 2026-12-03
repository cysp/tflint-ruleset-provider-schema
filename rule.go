package main

import (
	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

type discardedAttributeRule struct {
	tflint.DefaultRule
}

func (*discardedAttributeRule) Name() string              { return "provider_schema_discarded_object_attribute" }
func (*discardedAttributeRule) Enabled() bool             { return true }
func (*discardedAttributeRule) Severity() tflint.Severity { return tflint.ERROR }

func (*discardedAttributeRule) Link() string {
	return "https://github.com/cysp/tflint-ruleset-provider-schema#rule-scope"
}

func (r *discardedAttributeRule) Check(runner tflint.Runner) error {
	mod, root, err := readRootModule(runner)
	if err != nil || len(mod.resources) == 0 {
		return err
	}

	schemas, err := loadProviderSchemas(root)
	if err != nil {
		return err
	}

	issues := discardedAttributes{}
	scope := moduleScope(runner, mod)
	reader := scope.reader()

	inspections := map[*tfjson.SchemaBlock]*resourceInspection{}

	for name, resource := range mod.resources {
		schema := mod.resourceSchema(name.typ, resource.provider, schemas.Schemas)
		if schema == nil {
			continue
		}

		inspection := inspections[schema]
		if inspection == nil {
			inspection = newResourceInspection(runner, schema)
			inspections[schema] = inspection
		}

		ordinal := 0
		for instance := range resource.instances(scope, reader) {
			inspection.layout.check(resource.bodies, reader, instance, inspection.instance(name, resource, ordinal), issues.report)
			ordinal++
		}
	}

	return issues.emit("The provider's object type", func(message string, at hcl.Range) error { return runner.EmitIssue(r, message, at) })
}
