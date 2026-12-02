package main

import (
	"maps"
	"slices"

	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/zclconf/go-cty/cty"
)

// The HCL schema describes the authored body. The provider schema supplies
// the target type of each effective attribute or child block.
type blockLayout struct {
	attrs    map[string]*tfjson.SchemaAttribute
	body     hcl.BodySchema
	children map[string]*blockLayout
}

func resourceBlock(schema *tfjson.SchemaBlock, legacy bool) *blockLayout {
	layout := &blockLayout{attrs: schema.Attributes, children: map[string]*blockLayout{}}

	for name, attr := range schema.Attributes {
		if attr.AttributeNestedType == nil && !containsObject(attr.AttributeType) {
			continue
		}

		layout.body.Attributes = append(layout.body.Attributes, hcl.AttributeSchema{Name: name})

		typ := attr.AttributeType
		if legacy && (typ.IsListType() || typ.IsSetType()) && typ.ElementType().IsObjectType() {
			fields := map[string]*tfjson.SchemaAttribute{}
			for key, childType := range typ.ElementType().AttributeTypes() {
				fields[key] = &tfjson.SchemaAttribute{AttributeType: childType}
			}

			// When both interpretations are available HCL JSON chooses an attribute.
			layout.body.Blocks = append(layout.body.Blocks, hcl.BlockHeaderSchema{Type: name})
			element := &tfjson.SchemaBlock{Attributes: fields}
			layout.children[name] = resourceBlock(element, permitsBlockAttributes(element))
		}
	}

	for name, child := range schema.NestedBlocks {
		header := hcl.BlockHeaderSchema{Type: name}
		if child.NestingMode == tfjson.SchemaNestingModeMap {
			header.LabelNames = []string{"key"}
		}

		layout.body.Blocks = append(layout.body.Blocks, header)
		layout.children[name] = resourceBlock(child.Block, legacy)
	}

	layout.body.Blocks = append(layout.body.Blocks, hcl.BlockHeaderSchema{Type: "dynamic", LabelNames: []string{"type"}})

	return layout
}

// Primitive values and collections of primitives cannot discard object keys.
func containsObject(typ cty.Type) bool {
	for typ.IsCollectionType() {
		typ = typ.ElementType()
	}

	if typ.IsTupleType() {
		return slices.ContainsFunc(typ.TupleElementTypes(), containsObject)
	}

	return typ.IsObjectType()
}

// Terraform disables its legacy block-to-attribute decoder for resource
// schemas containing types the legacy provider SDK could not describe.
func permitsBlockAttributes(schema *tfjson.SchemaBlock) bool {
	for _, attr := range schema.Attributes {
		typ := attr.AttributeType
		if attr.AttributeNestedType != nil || typ.IsObjectType() || typ.IsTupleType() ||
			typ.IsMapType() && typ.ElementType().IsObjectType() {
			return false
		}

		if typ.IsCollectionType() {
			element := typ.ElementType()
			if element.IsCollectionType() && !element.ElementType().IsPrimitiveType() {
				return false
			}
		}
	}

	for _, child := range schema.NestedBlocks {
		if !permitsBlockAttributes(child.Block) {
			return false
		}
	}

	return true
}

func (layout *blockLayout) check(bodies []hcl.Body, reader expressionReader, scope evaluationScope, bindings expandedBody, report reportIssue) {
	attrs, blocks := layout.effectiveBody(bodies)

	reader.eval = scope.evaluate
	if _, shadowed := scope.iterators["local"]; shadowed {
		reader.locals = nil
	}

	for name, attr := range attrs {
		source := sourceExpr{expr: attr.Expr}
		if !scope.unbound && scope.dependsOnIterator(attr.Expr) && !scope.deferred(attr.Expr) {
			source.bound = bindings.attribute(attr)
		}

		reader.checkAttribute(source, layout.attrs[name], report)
	}

	for name, children := range blocks {
		childLayout := layout.children[name]
		if childLayout == nil || attrs[name] != nil {
			continue
		}

		for _, block := range children {
			if block.Type == "dynamic" {
				childLayout.checkDynamic(block, reader, scope, bindings, report)
			} else {
				childLayout.check([]hcl.Body{block.Body}, reader, scope, bindings.child(block, 0), report)
			}
		}
	}
}

// An override replaces an argument by name and all blocks of a given type
// together. An empty dynamic iterator still replaces earlier static blocks.
func (layout *blockLayout) effectiveBody(bodies []hcl.Body) (hcl.Attributes, map[string]hcl.Blocks) {
	attrs := hcl.Attributes{}
	blocks := map[string]hcl.Blocks{}

	for _, body := range bodies {
		content, _, diags := body.PartialContent(&layout.body)
		if diags.HasErrors() {
			return nil, nil
		}

		maps.Copy(attrs, content.Attributes)

		current := map[string]hcl.Blocks{}

		for _, block := range content.Blocks {
			name := block.Type
			if name == "dynamic" {
				name = block.Labels[0]
			}

			current[name] = append(current[name], block)
		}

		maps.Copy(blocks, current)
	}

	return attrs, blocks
}

func (layout *blockLayout) checkDynamic(block *hcl.Block, reader expressionReader, scope evaluationScope, bindings expandedBody, report reportIssue) {
	content, diags := block.Body.Content(&hcl.BodySchema{
		Attributes: []hcl.AttributeSchema{{Name: "for_each", Required: true}, {Name: "iterator"}, {Name: "labels"}},
		Blocks:     []hcl.BlockHeaderSchema{{Type: "content"}},
	})
	if diags.HasErrors() || len(content.Blocks) != 1 {
		return
	}

	name := block.Labels[0]

	if decl := content.Attributes["iterator"]; decl != nil {
		ref, diags := hcl.AbsTraversalForExpr(decl.Expr)
		if diags.HasErrors() || len(ref) != 1 {
			return
		}

		name = ref.RootName()
	}

	collection := content.Attributes["for_each"].Expr
	values, ok := scope.evaluate(collection)
	body := []hcl.Body{content.Blocks[0].Body}

	protected := reader.protectedLookup(collection) || ok && values.IsMarked()
	if !ok {
		// A host-only function of an iterator can succeed even when its
		// inputs are marked. Its expanded block count would reveal them.
		marked, _ := reader.inputProtection(collection)
		protected = protected || marked
	}

	if protected || scope.deferred(collection) {
		for instance := range reader.publicInstances(scope, name, collection, protected) {
			layout.check(body, reader, instance, bindings.child(block, 0), report)
		}

		return
	}

	if !ok || !values.IsKnown() {
		// The host can expand a Terraform function whose arguments use an
		// outer iterator. Its generated bodies prove cardinality even when
		// our local HCL context cannot evaluate the function.
		if !scope.unbound {
			if count := bindings.count(block); count > 0 {
				for i := range count {
					layout.check(body, reader, scope.withIterator(name, cty.DynamicVal), bindings.child(block, i), report)
				}

				return
			}
		}

		if !ok {
			return
		}
	}

	ordinal := 0
	for instance := range scope.collection(name, values) {
		layout.check(body, reader, instance, bindings.child(block, ordinal), report)
		ordinal++
	}
}
