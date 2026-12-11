package main

import (
	"maps"

	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
)

// Ask TFLint for just the attribute value or generated block being inspected.
// The SDK expands resources and dynamic blocks in Terraform iteration order.
// Each lookup stays within the matching parent instance.
type bindingRequest struct{ attr, block string }

type expandedBody func(bindingRequest, string) *hclext.BodyContent

// One SDK request expands all declarations of a resource type. Share that
// result across the module while retaining each declaration's own instances.
type resourceInspection struct {
	layout *blockLayout
	runner tflint.Runner
	cache  map[bindingRequest]map[string][]*hclext.BodyContent
}

func newResourceInspection(runner tflint.Runner, schema *tfjson.SchemaBlock) *resourceInspection {
	return &resourceInspection{
		layout: resourceBlock(schema, permitsBlockAttributes(schema)),
		runner: runner,
		cache:  map[bindingRequest]map[string][]*hclext.BodyContent{},
	}
}

func (inspection *resourceInspection) instance(name resourceName, resource resourceConfig, index int) expandedBody {
	return func(request bindingRequest, filename string) *hclext.BodyContent {
		if filename != resource.primary || !resource.bindsPrimary(filename) {
			return nil
		}

		resources, loaded := inspection.cache[request]
		if !loaded {
			resources = inspection.expandedResources(name.typ, request)
			inspection.cache[request] = resources
		}

		bodies := resources[name.name]
		if index >= len(bodies) {
			return nil
		}

		return bodies[index]
	}
}

func (inspection *resourceInspection) expandedResources(resourceType string, request bindingRequest) map[string][]*hclext.BodyContent {
	schema := inspection.layout.bindingSchema(request)
	if schema == nil {
		return nil
	}

	includeEscapeBlock(schema)

	content, err := inspection.runner.GetResourceContent(resourceType, schema, nil)
	if err != nil {
		return nil
	}

	bodies := map[string][]*hclext.BodyContent{}

	for _, resource := range content.Blocks {
		name := resource.Labels[1]
		bodies[name] = append(bodies[name], mergeExpandedEscape(resource.Body))
	}

	return bodies
}

func includeEscapeBlock(schema *hclext.BodySchema) {
	escaped := *schema
	schema.Blocks = append(schema.Blocks, hclext.BlockSchema{Type: "_", Body: &escaped})
}

func mergeExpandedEscape(body *hclext.BodyContent) *hclext.BodyContent {
	for _, escape := range body.Blocks.OfType("_") {
		maps.Copy(body.Attributes, escape.Body.Attributes)
		body.Blocks = append(body.Blocks, escape.Body.Blocks...)
	}

	return body
}

// An unrelated malformed nested block should not hide a bound argument.
func (layout *blockLayout) bindingSchema(request bindingRequest) *hclext.BodySchema {
	body := &hclext.BodySchema{}
	if layout.attrs[request.attr] != nil {
		body.Attributes = []hclext.AttributeSchema{{Name: request.attr}}
	}

	for _, header := range layout.body.Blocks {
		nested := layout.children[header.Type]
		if nested == nil {
			continue
		}

		child := nested.bindingSchema(request)
		if child == nil && request.block == header.Type {
			child = &hclext.BodySchema{}
		}

		if child != nil {
			body.Blocks = append(body.Blocks, hclext.BlockSchema{Type: header.Type, LabelNames: header.LabelNames, Body: child})
		}
	}

	if len(body.Attributes) == 0 && len(body.Blocks) == 0 {
		return nil
	}

	return body
}

func (parent expandedBody) child(block *hcl.Block, index int) expandedBody {
	return func(request bindingRequest, filename string) *hclext.BodyContent {
		body := parent(request, filename)
		if body == nil {
			return nil
		}

		remaining := index

		for _, child := range body.Blocks {
			if child.DefRange == block.DefRange {
				if remaining == 0 {
					return child.Body
				}

				remaining--
			}
		}

		return nil
	}
}

func (parent expandedBody) count(block *hcl.Block) int {
	body := parent(bindingRequest{block: block.Labels[0]}, block.DefRange.Filename)
	if body == nil {
		return 0
	}

	count := 0

	for _, child := range body.Blocks {
		if child.DefRange == block.DefRange {
			count++
		}
	}

	return count
}

func (parent expandedBody) attribute(attr *hcl.Attribute) cty.Value {
	return attributeValue(parent(bindingRequest{attr: attr.Name}, attr.Range.Filename), attr)
}

func attributeValue(body *hclext.BodyContent, attr *hcl.Attribute) cty.Value {
	if body != nil {
		if candidate := body.Attributes[attr.Name]; candidate != nil && candidate.Expr.Range() == attr.Expr.Range() {
			if bound, ok := candidate.Expr.(*hclext.BoundExpr); ok {
				return bound.Val
			}
		}
	}

	return cty.NilVal
}
