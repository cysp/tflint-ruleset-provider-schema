package main

import (
	"fmt"
	"maps"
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

	report := func(message string, at hcl.Range) error { return runner.EmitIssue(r, message, at) }

	reader := expressionReader{files: mod.files, locals: mod.locals, resolved: map[string]shape{}}

	for name, resource := range mod.resources {
		schema := mod.resourceSchema(name.typ, resource.provider, schemas.Schemas)

		if schema == nil {
			continue
		}

		err = reader.checkBlock(resource.bodies, schema, report)
		if err != nil {
			return err
		}
	}

	return nil
}

// Only direct resource bodies can have overlays. An override replaces an
// argument by name, and all nested blocks of a given type together.
func (reader expressionReader) checkBlock(bodies []hcl.Body, schema *tfjson.SchemaBlock, report reportIssue) error {
	request := &hcl.BodySchema{}
	for name := range schema.Attributes {
		request.Attributes = append(request.Attributes, hcl.AttributeSchema{Name: name})
	}

	for name, child := range schema.NestedBlocks {
		header := hcl.BlockHeaderSchema{Type: name}
		if child.NestingMode == tfjson.SchemaNestingModeMap {
			header.LabelNames = []string{"key"}
		}

		request.Blocks = append(request.Blocks, header)
	}

	request.Blocks = append(request.Blocks, hcl.BlockHeaderSchema{Type: "dynamic", LabelNames: []string{"type"}})

	attrs := hcl.Attributes{}
	blocks := map[string]hcl.Blocks{}

	for _, body := range bodies {
		content, _, diags := body.PartialContent(request)
		if diags.HasErrors() {
			// A malformed override can hide earlier values in this block.
			return nil
		}

		maps.Copy(attrs, content.Attributes)

		current := map[string]hcl.Blocks{}

		for _, block := range content.Blocks {
			if block.Type == "dynamic" {
				// A dynamic block also replaces older blocks of the target type.
				target := block.Labels[0]
				if _, ok := current[target]; !ok {
					current[target] = nil
				}
			} else {
				current[block.Type] = append(current[block.Type], block)
			}
		}

		maps.Copy(blocks, current)
	}

	for name, attr := range attrs {
		err := reader.checkAttribute(sourceExpr{expr: attr.Expr}, schema.Attributes[name], report)
		if err != nil {
			return err
		}
	}

	for name, children := range blocks {
		for _, child := range children {
			err := reader.checkBlock([]hcl.Body{child.Body}, schema.NestedBlocks[name].Block, report)
			if err != nil {
				return err
			}
		}
	}

	return nil
}
