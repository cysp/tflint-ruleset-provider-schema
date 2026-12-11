package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

func moduleBlockGroups(files map[string]*hcl.File) (map[string]hcl.Blocks, error) {
	groups := map[string]hcl.Blocks{}

	for _, name := range moduleFileOrder(files) {
		body := files[name].Body

		var blocks hcl.Blocks

		if native, ok := body.(*hclsyntax.Body); ok {
			for _, block := range native.Blocks {
				blocks = append(blocks, block.AsHCLBlock())
			}
		} else {
			// JSON needs a schema to distinguish block labels from properties.
			headers := []hcl.BlockHeaderSchema{
				{Type: "resource", LabelNames: []string{"type", "name"}},
				{Type: "data", LabelNames: []string{"type", "name"}},
				{Type: "ephemeral", LabelNames: []string{"type", "name"}},
				{Type: "action", LabelNames: []string{"type", "name"}},
				{Type: "module", LabelNames: []string{"name"}},
				{Type: "output", LabelNames: []string{"name"}},
				{Type: "variable", LabelNames: []string{"name"}},
				{Type: "provider", LabelNames: []string{"name"}},
				{Type: "check", LabelNames: []string{"name"}},
				{Type: "locals"},
				{Type: "terraform"},
				{Type: "import"},
			}

			content, _, diags := body.PartialContent(&hcl.BodySchema{Blocks: headers})
			if diags.HasErrors() {
				return nil, fmt.Errorf("reading blocks in %s: %w", name, diags)
			}

			blocks = content.Blocks
		}

		for _, block := range blocks {
			key := blockIdentity(block)
			groups[key] = append(groups[key], block)
		}
	}

	return groups, nil
}

func blockIdentity(block *hcl.Block) string {
	labels := append([]string{block.Type}, block.Labels...)
	switch block.Type {
	case "provider":
		if alias := blockAttributes(block, "alias")["alias"]; alias != nil {
			if name, ok := literalString(alias.Expr); ok {
				labels = append(labels, name)
			}
		}
	case "import", "moved", "removed":
		labels = append(labels, block.DefRange.String())
	}

	return strings.Join(labels, "\x00")
}

// Inline conversions have their own target even inside an untyped argument.
// Resolve the effective body and lexical bindings before inspecting the call.
func checkInlineConversions(groups map[string]hcl.Blocks, scope evaluationScope, report reportIssue) {
	reader := scope.reader()
	reader.explicit = true

	for _, layers := range groups {
		fields := fieldsWithConversions(layers, reader)
		if len(fields) == 0 {
			continue
		}

		var repeat repetition

		switch layers[0].Type {
		case "resource", "module", "data", "ephemeral", "action", "import":
			repeat = repetitionFrom(mergedAttributes(layers, []string{"count", "for_each"})).effective()
			if repeat.forEach == nil {
				delete(fields, "for_each")
			}
		}

		if repeat.count != nil || repeat.forEach != nil {
			for _, name := range []string{"count", "for_each"} {
				for _, field := range fields[name] {
					field.inspect(scope, reader, report)
				}

				delete(fields, name)
			}
		}

		if len(fields) == 0 {
			continue
		}

		if layers[0].Type == "import" && repeat.forEach != nil {
			inspectCollectionFields(fields, scope, reader, "each", repeat.forEach, report)

			continue
		}

		for instance := range repeat.instances(scope, reader) {
			inspectFields(fields, instance, reader, report)
		}
	}
}

func fieldsWithConversions(layers hcl.Blocks, reader expressionReader) map[string][]inlineField {
	fields := effectiveInlineFields(layers)
	switch layers[0].Type {
	case "variable":
		// Variable defaults, type strings and descriptions use literal decoding.
		fields = map[string][]inlineField{"validation": fields["validation"]}
	case "output":
		fields = map[string][]inlineField{"value": fields["value"], "precondition": fields["precondition"]}
	}

	for name, parts := range fields {
		parts = slices.DeleteFunc(parts, func(part inlineField) bool { return !part.hasConversion(reader) })
		if len(parts) == 0 {
			delete(fields, name)
		} else {
			fields[name] = parts
		}
	}

	return fields
}

type inlineField struct {
	expr  hcl.Expression
	block *hcl.Block
}

// Find calls before expanding repeated resources. A module with a large count
// and no explicit conversions needs no per-instance expression evaluation.
func (field inlineField) hasConversion(reader expressionReader) bool {
	if field.expr != nil {
		return reader.containsConversion(field.expr)
	}

	if body, ok := field.block.Body.(*hclsyntax.Body); ok {
		return containsConvertCall(body)
	}

	for _, parts := range fieldsInBody(field.block.Body, true) {
		for _, part := range parts {
			if part.hasConversion(reader) {
				return true
			}
		}
	}

	return false
}

func (reader expressionReader) containsConversion(expr hcl.Expression) bool {
	if hcljson.IsJSONExpression(expr) {
		return reader.anyJSONChild(expr, reader.containsConversion)
	}

	node, ok := expr.(hclsyntax.Node)

	return ok && containsConvertCall(node)
}

func containsConvertCall(node hclsyntax.Node) bool {
	found := false
	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		if call, ok := child.(*hclsyntax.FunctionCallExpr); ok && strings.TrimPrefix(call.Name, "core::") == "convert" {
			found = true
		}

		return nil
	})

	return found
}

func attributeFields(body hcl.Body) map[string][]inlineField {
	current := map[string][]inlineField{}

	attrs, _ := body.JustAttributes()
	for name, attr := range attrs {
		current[name] = []inlineField{{expr: attr.Expr}}
	}

	return current
}

// Terraform modules accept an argument named dynamic. Only interpret a JSON
// property of that name as a generated block in bodies that allow them.
func fieldsInBody(body hcl.Body, dynamicBlocks bool) map[string][]inlineField {
	current := attributeFields(body)

	if native, ok := body.(*hclsyntax.Body); ok {
		for _, block := range native.Blocks {
			name := block.Type
			if dynamicBlocks && name == "dynamic" && len(block.Labels) == 1 {
				name = block.Labels[0]
			}

			current[name] = append(current[name], inlineField{block: block.AsHCLBlock()})
		}
	} else if _, exists := current["dynamic"]; dynamicBlocks && exists {
		content, _, _ := body.PartialContent(&hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "dynamic", LabelNames: []string{"type"}}}})

		delete(current, "dynamic")

		for _, block := range content.Blocks {
			name := block.Labels[0]
			current[name] = append(current[name], inlineField{block: block})
		}
	}

	return current
}

func effectiveInlineFields(layers hcl.Blocks) map[string][]inlineField {
	fields := map[string][]inlineField{}

	for _, layer := range layers {
		current := fieldsInBody(layer.Body, layer.Type != "module")
		switch layer.Type {
		case "resource", "data", "ephemeral", "module":
			mergeInlineEscape(current, layer)
		}

		maps.Copy(fields, current)
	}

	return fields
}

func mergeInlineEscape(fields map[string][]inlineField, layer *hcl.Block) {
	if _, found := fields["_"]; !found {
		return
	}

	escapes, _, _ := layer.Body.PartialContent(&hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "_"}}})

	delete(fields, "_")

	for _, escape := range escapes.Blocks {
		if layer.Type == "module" {
			maps.Copy(fields, attributeFields(escape.Body))

			continue
		}

		for name, parts := range fieldsInBody(escape.Body, true) {
			// Keep provider arguments that share a name with a Terraform
			// meta-argument in their own namespace across override layers.
			switch name {
			case "count", "for_each", "depends_on", "provider", "locals", "lifecycle", "connection", "provisioner":
				name = "_." + name
			}

			fields[name] = parts
		}
	}
}

func inspectFields(fields map[string][]inlineField, scope evaluationScope, reader expressionReader, report reportIssue) {
	reader.eval = scope.evaluate
	reader = reader.shadowedBy(scope.iterators)

	for _, parts := range fields {
		for _, part := range parts {
			part.inspect(scope, reader, report)
		}
	}
}

func (field inlineField) inspect(scope evaluationScope, reader expressionReader, report reportIssue) {
	if field.expr != nil {
		reader.inspectInline(field.expr, nil, report)

		return
	}

	block := field.block

	fields := fieldsInBody(block.Body, true)
	if block.Type != "dynamic" {
		inspectFields(fields, scope, reader, report)

		return
	}

	attrs := blockAttributes(block, "iterator", "for_each")
	if attrs["for_each"] == nil {
		return
	}

	name := block.Labels[0]

	if attr := attrs["iterator"]; attr != nil {
		ref, diags := hcl.AbsTraversalForExpr(attr.Expr)
		if diags.HasErrors() || len(ref) != 1 {
			return
		}

		name = ref.RootName()
	}

	expr := attrs["for_each"].Expr
	reader.inspectInline(expr, nil, report)
	delete(fields, "for_each")
	inspectCollectionFields(fields, scope, reader, name, expr, report)
}

// Dynamic and import blocks can iterate lists and tuples as well as maps and sets.
func inspectCollectionFields(fields map[string][]inlineField, scope evaluationScope, reader expressionReader, name string, expr hcl.Expression, report reportIssue) {
	value, ok := reader.value(expr)
	if !ok || value.IsNull() {
		return
	}

	if value.IsMarked() || scope.deferred(expr) || reader.protectedLookup(expr) {
		for instance := range reader.publicInstances(scope, name, expr, true) {
			inspectFields(fields, instance, reader, report)
		}

		return
	}

	for instance := range scope.collection(name, value) {
		inspectFields(fields, instance, reader, report)
	}
}

func (reader expressionReader) inspectInline(expr hcl.Expression, use *hcl.Range, report reportIssue) {
	if hcljson.IsJSONExpression(expr) {
		if template, ok := reader.decodedTemplate(expr.Range()); ok {
			if template != nil {
				reader.inspectInline(template, expr.Range().Ptr(), report)
			}

			return
		}

		pairs, _ := hcl.ExprMap(expr)
		for _, pair := range pairs {
			reader.inspectInline(pair.Key, nil, report)
			reader.inspectInline(pair.Value, nil, report)
		}

		items, _ := hcl.ExprList(expr)
		for _, item := range items {
			reader.inspectInline(item, nil, report)
		}

		return
	}

	node, ok := expr.(hclsyntax.Node)
	if !ok {
		return
	}

	walker := conversionWalker{reader: reader, use: use, report: report}
	_ = hclsyntax.Walk(node, &walker)
}

type conversionWalker struct {
	reader expressionReader
	use    *hcl.Range
	report reportIssue
	skip   hclsyntax.Node
}

func (walk *conversionWalker) Enter(node hclsyntax.Node) hcl.Diagnostics {
	if walk.skip != nil {
		return nil
	}

	switch expr := node.(type) {
	case *hclsyntax.FunctionCallExpr:
		if strings.TrimPrefix(expr.Name, "core::") == "try" && !expr.ExpandFinal {
			walk.skip = expr
			for _, arg := range expr.Args {
				walk.reader.inspectInline(arg, walk.use, walk.report)

				if walk.reader.evaluationEvidence(arg) != evaluationError {
					break
				}
			}

			return nil
		}

		if strings.TrimPrefix(expr.Name, "core::") == "convert" && !expr.ExpandFinal && len(expr.Args) == 2 {
			target := parseConstraint(expr.Args[1])

			sink := walk.report
			if walk.use != nil {
				sink = func(key, hint string, _ hcl.Range) { walk.report(key, hint, *walk.use) }
			}

			target.checkDefaults(constantReader(walk.reader.files), sink)
			target.check(walk.reader, sourceExpr{expr: expr.Args[0], use: walk.use}, sink)
		}
	case *hclsyntax.BinaryOpExpr:
		if walk.reader.shortCircuits(expr) {
			walk.skip = expr
			walk.reader.inspectInline(expr.LHS, walk.use, walk.report)
		}
	case *hclsyntax.ConditionalExpr:
		walk.skip = expr
		walk.reader.inspectInline(expr.Condition, walk.use, walk.report)

		if condition, known := walk.reader.publicBool(expr.Condition); known {
			branch := expr.FalseResult
			if condition {
				branch = expr.TrueResult
			}

			walk.reader.inspectInline(branch, walk.use, walk.report)
		}
	case *hclsyntax.ForExpr:
		walk.skip = expr
		walk.inspectFor(expr)
	case *hclsyntax.SplatExpr:
		walk.skip = expr
		walk.reader.inspectInline(expr.Source, walk.use, walk.report)

		if splatHasElement(walk.reader.iterationInput(expr.Source)) {
			walk.reader.inspectInline(expr.Each, walk.use, walk.report)
		}
	}

	return nil
}

func (walk *conversionWalker) Exit(node hclsyntax.Node) hcl.Diagnostics {
	// ChildScope contains a map and cannot be compared as an interface.
	switch node.(type) {
	case *hclsyntax.BinaryOpExpr, *hclsyntax.ConditionalExpr, *hclsyntax.ForExpr, *hclsyntax.FunctionCallExpr, *hclsyntax.SplatExpr:
		if node == walk.skip {
			walk.skip = nil
		}
	}

	return nil
}

// A splat visits each list, set or tuple element. It treats any other
// non-null value, including an empty map or object, as a single element.
func splatHasElement(value cty.Value) bool {
	if value.IsMarked() || !value.Range().DefinitelyNotNull() {
		return false
	}

	typ := value.Type()
	if typ.IsListType() || typ.IsSetType() || typ.IsTupleType() {
		for range knownElements(value) {
			return true
		}

		return false
	}

	return typ != cty.DynamicPseudoType
}

// The left operand is always a guard. Only a known public controlling value
// can make a conversion in the right operand irrelevant to the result.
func (reader expressionReader) shortCircuits(expr *hclsyntax.BinaryOpExpr) bool {
	if expr.Op != hclsyntax.OpLogicalAnd && expr.Op != hclsyntax.OpLogicalOr {
		return false
	}

	left, known := reader.publicBool(expr.LHS)

	return known && left == (expr.Op == hclsyntax.OpLogicalOr)
}

func (reader expressionReader) publicBool(expr hcl.Expression) (bool, bool) {
	value, ok := reader.selectorValue(expr)
	if !ok || value.IsMarked() || !value.IsKnown() || value.IsNull() {
		return false, false
	}

	value, err := convert.Convert(value, cty.Bool)
	if err != nil {
		return false, false
	}

	return value.True(), true
}

func (walk *conversionWalker) inspectFor(loop *hclsyntax.ForExpr) {
	if !containsConvertCall(loop) {
		return
	}

	reader := walk.reader
	reader.inspectInline(loop.CollExpr, walk.use, walk.report)

	input := reader.iterationInput(loop.CollExpr)
	if !knownCollection(input) {
		return
	}

	for key, value := range input.Elements() {
		scoped := reader.iterationScope(loop, key, value)
		if loop.CondExpr != nil {
			scoped.inspectInline(loop.CondExpr, walk.use, walk.report)

			if keep, known := scoped.publicBool(loop.CondExpr); !known || !keep {
				continue
			}
		}

		if loop.KeyExpr != nil {
			scoped.inspectInline(loop.KeyExpr, walk.use, walk.report)
		}

		scoped.inspectInline(loop.ValExpr, walk.use, walk.report)
	}
}
