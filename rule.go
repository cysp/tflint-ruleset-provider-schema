package main

import (
	"fmt"
	"path/filepath"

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
	// TFLint can attribute child-module issues to input variables, but a
	// literal key belongs to the module that authored it.
	path, err := runner.GetModulePath()
	if err != nil {
		return fmt.Errorf("reading module path: %w", err)
	}

	if !path.IsRoot() {
		return nil
	}

	mod, err := readModule(runner)
	if err != nil || len(mod.resources) == 0 {
		return err
	}

	original, err := runner.GetOriginalwd()
	if err != nil {
		return fmt.Errorf("reading original working directory: %w", err)
	}

	root := mod.dir
	if !filepath.IsAbs(root) {
		root = filepath.Join(original, root)
	}

	schemas, err := loadProviderSchemas(root)
	if err != nil {
		return err
	}

	issues := discardedAttributes{}
	scope := moduleScope(runner, mod)
	reader := expressionReader{eval: scope.evaluate, moduleEval: scope.evaluate, files: mod.files, locals: mod.locals, resolved: map[string]shape{}}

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

	return issues.emit(func(message string, at hcl.Range) error { return runner.EmitIssue(r, message, at) })
}
