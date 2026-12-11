package main

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

// A shared definition supplies the expression. Its consumer owns the diagnostic.
type sourceExpr struct {
	expr  hcl.Expression
	use   *hcl.Range
	bound cty.Value         // value bound to this expression before the checked conversion
	scope *expressionReader // lexical bindings of an authored comprehension body
}

// Read one level at a time. The target type determines which children matter.
type shape struct {
	items             []objectItem
	elements          []sourceExpr
	unindexedElements []sourceExpr // present in every result, after a segment of unknown length
	scope             *expressionReader
	use               *hcl.Range // overrides descendant locations at a shared use or JSON string
	present           map[string]bool
	complete          bool       // every object key is known
	unordered         bool       // a set can be visited but cannot be indexed
	partialElements   bool       // additional positions or the total length may be unknown
	nonemptyChoice    bool       // every alternative has an element, even with disjoint keys
	restricted        bool       // evaluated names could disclose a protected selector
	unknownUse        *hcl.Range // sole possible source of additional merge keys
}

func (s shape) hasElement() bool {
	return s.nonemptyChoice || len(s.items) > 0 || len(s.elements) > 0 || len(s.unindexedElements) > 0
}

func (s shape) members(yield func(objectItem) bool) {
	for _, item := range s.items {
		item.value = s.child(item.value)
		if s.use != nil {
			item.keyRange = *s.use
		}

		if !yield(item) {
			return
		}
	}
}

func (s shape) indexedElements(yield func(int, sourceExpr) bool) {
	for i, elem := range s.elements {
		if !yield(i, s.child(elem)) {
			return
		}
	}
}

func (s shape) child(source sourceExpr) sourceExpr {
	if source.scope == nil {
		source.scope = s.scope
	}

	if s.use != nil {
		source.use = s.use
	}

	return source
}

func (s shape) allElements(yield func(sourceExpr) bool) {
	for _, elem := range s.indexedElements {
		if !yield(elem) {
			return
		}
	}

	for _, elem := range s.unindexedElements {
		if !yield(s.child(elem)) {
			return
		}
	}
}

func appendElement(s *shape, elem sourceExpr) {
	if s.partialElements {
		s.unindexedElements = append(s.unindexedElements, elem)
	} else {
		s.elements = append(s.elements, elem)
	}
}

type expressionReader struct {
	checkingHost         bool
	explicit             bool // an explicit conversion can be skipped by a caught evaluation error
	requireValueEvidence bool
	eval                 func(hcl.Expression) (cty.Value, bool)
	module               *evaluationScope
	variables            map[string]cty.Value
	files                map[string]*hcl.File
	locals               hcl.Attributes
	resolved             map[string]shape
	active               map[hcl.Expression]bool
	checkingOrder        map[hcl.Range]bool
	template             *jsonTemplate
}

func (source sourceExpr) reader(fallback expressionReader) expressionReader {
	if source.scope != nil {
		return *source.scope
	}

	return fallback
}

func (reader expressionReader) read(source sourceExpr) shape {
	reader = source.reader(reader)

	value := reader.inspectBound(source.expr, source.bound)
	if source.bound != cty.NilVal {
		value = overlayShape(value, source.bound, source.expr.Range())
	}

	if value.scope == nil {
		value.scope = source.scope
	}

	if source.use != nil {
		value.use = source.use
	}

	return value
}

func (reader expressionReader) inspect(expr hcl.Expression) shape {
	return reader.inspectBound(expr, cty.NilVal)
}

func (reader expressionReader) inspectBound(expr hcl.Expression, value cty.Value) shape {
	if expr == nil {
		return shape{}
	}

	if bound, ok := expr.(*hclext.BoundExpr); ok {
		return reader.read(sourceExpr{expr: bound.UnwrapExpression(), bound: bound.Val})
	}

	if alternatives, ok := expr.(*possibleValues); ok {
		return reader.commonShape(alternatives.options, alternatives.Range())
	}

	if child, ok := expr.(*recoveredChild); ok {
		return child.results.shape(reader, expr.Range())
	}

	if group, ok := expr.(*generatedGroup); ok {
		return group.shape
	}

	if converted, ok := expr.(*convertedDefault); ok {
		return converted.authored
	}

	expr = unwrapValue(expr)
	// Selecting a member can revisit the same authored expression even after
	// the enclosing local's shallow shape has been cached.
	if _, native := expr.(hclsyntax.Expression); native || hcljson.IsJSONExpression(expr) {
		if reader.active[expr] {
			return shape{}
		}

		if reader.active == nil {
			reader.active = map[hcl.Expression]bool{}
		}

		reader.active[expr] = true
		defer delete(reader.active, expr)
	}

	if loop, ok := expr.(*hclsyntax.ForExpr); ok {
		return reader.comprehension(loop, value)
	}

	authored := reader.authored(expr)
	if !authored.complete && authored.elements == nil && reader.protectedLookup(expr) {
		authored.restricted = true
	}

	return reader.withEvaluation(expr, authored)
}

func (reader expressionReader) authored(expr hcl.Expression) shape {
	if member, nonNull := reader.singletonMember(expr); member.expr != nil && (!reader.explicit || nonNull) {
		return reader.read(member)
	}

	pairs, diags := hcl.ExprMap(expr)
	if !diags.HasErrors() {
		return reader.literalObject(expr, pairs)
	}

	list, diags := hcl.ExprList(expr)
	if !diags.HasErrors() {
		return authoredSequence(list)
	}

	if hcljson.IsJSONExpression(expr) {
		return reader.jsonValue(expr)
	}

	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok {
		return reader.authoredCall(call)
	}

	// Terraform merge ignores null arguments.
	if literal, ok := expr.(*hclsyntax.LiteralValueExpr); ok && literal.Val.IsNull() {
		return shape{complete: true}
	}

	switch node := expr.(type) {
	case *hclsyntax.ScopeTraversalExpr:
		return reader.local(node)
	case *hclsyntax.RelativeTraversalExpr:
		source := reader.inspect(node.Source)

		return reader.traverse(source, node.Traversal, node.Range())
	case *hclsyntax.IndexExpr:
		return reader.indexed(node)
	case *hclsyntax.SplatExpr:
		return reader.splatAlternatives(node).sequence.shape(node.Range())
	case *hclsyntax.ConditionalExpr:
		return reader.conditional(node)
	}

	return shape{}
}

func (reader expressionReader) authoredCall(call *hclsyntax.FunctionCallExpr) shape {
	switch strings.TrimPrefix(call.Name, "core::") {
	case "values", "reverse", "one", "flatten":
		if !call.ExpandFinal && len(call.Args) == 1 {
			return reader.functionAlternatives(call).shape(reader, call.Range())
		}
	case "concat":
		return reader.concat(call)
	case "merge":
		return reader.merge(call)
	case "try", "lookup", "coalescelist":
		if !call.ExpandFinal {
			value, ok := reader.publicOperand(call)

			marked, _ := reader.inputProtection(call)
			if !ok || !value.IsWhollyKnown() || marked || reader.unresolvedInputs(call, map[string]bool{}) {
				return reader.fallbackShape(call)
			}
		}
	}

	if operation, ok := iteratorFunctions[call.Name]; ok && reader.foldedRecovery(call) {
		results := reader.replayFunction(call, operation)
		result := results.shape(reader, call.Range())
		result.restricted = true

		return result
	}

	return shape{}
}

func (reader expressionReader) indexed(node *hclsyntax.IndexExpr) shape {
	key, ok := reader.selectorValue(node.Key)

	if ok {
		source := reader.inspect(node.Collection)

		value := reader.selectKey(source, key, node.Range())

		value.restricted = value.restricted || source.restricted || key.IsMarked()
		if source.use != nil {
			value.use = node.Range().Ptr()
		}

		return value
	}

	return shape{}
}

func authoredSequence(list []hcl.Expression) shape {
	elements := make([]sourceExpr, len(list))
	for i, elem := range list {
		elements[i].expr = elem
	}

	return shape{elements: elements}
}

type jsonTemplate struct {
	span            hcl.Range
	unknownSelector bool
}

// Decode the authored template directly. Evaluating a JSON string with a nil
// HCL context passes it through cty, which NFC-normalizes identifiers inside it.
//
//nolint:ireturn // A JSON string can contain a wrapped expression or an interpolated string.
func (reader expressionReader) decodedTemplate(span hcl.Range) (hclsyntax.Expression, bool) {
	file := reader.files[span.Filename]
	if file == nil || !span.CanSliceBytes(file.Bytes) {
		return nil, false
	}

	var template *string

	err := json.Unmarshal(span.SliceBytes(file.Bytes), &template)
	if err != nil || template == nil {
		// A JSON null, like a native null, contributes no merge keys.
		return nil, err == nil
	}

	expr, diags := hclsyntax.ParseTemplate([]byte(*template), span.Filename, span.Start)

	return expr, !diags.HasErrors()
}

func (reader expressionReader) jsonValue(original hcl.Expression) shape {
	span := original.Range()

	expr, validTemplate := reader.decodedTemplate(span)
	if !validTemplate || expr == nil {
		return shape{complete: validTemplate}
	}

	wrap, ok := expr.(*hclsyntax.TemplateWrapExpr)
	if !ok {
		return shape{}
	}

	// TFLint can evaluate the entire JSON string, but individual native
	// subexpressions have no reliable source bytes after JSON decoding.
	whole, valid := reader.value(original)
	if valid {
		reader.template = &jsonTemplate{span: span}
	} else {
		whole = cty.NilVal
	}

	// Escapes make decoded offsets unreliable. Report at the enclosing string.
	decoded := reader.inspectBound(wrap.Wrapped, whole)

	decoded.use = &span
	if valid && reader.template.unknownSelector {
		// The host can know the selected value even when the decoded index
		// alone was unavailable. Preserve its actual children in that case.
		return overlayShape(decoded, whole, span)
	}

	return decoded
}

func (reader expressionReader) local(expr *hclsyntax.ScopeTraversalExpr) shape {
	traversal := expr.Traversal
	if len(traversal) < 2 || traversal.RootName() != "local" {
		return shape{}
	}

	name, ok := traversal[1].(hcl.TraverseAttr)
	if !ok || reader.locals[name.Name] == nil {
		return shape{}
	}

	value, ok := reader.resolved[name.Name]
	if !ok {
		// An alias or merge may refer back to a local still being resolved.
		reader.resolved[name.Name] = shape{}

		moduleReader := reader.inModule()

		value = moduleReader.read(sourceExpr{expr: reader.locals[name.Name].Expr, scope: &moduleReader})
		reader.resolved[name.Name] = value
	}

	value = reader.traverse(value, traversal[2:], expr.Range())
	value.use = expr.Range().Ptr()

	return value
}

func (reader expressionReader) concat(call *hclsyntax.FunctionCallExpr) shape {
	value, _ := reader.value(call)
	if call.ExpandFinal || knownCollection(value) && !reader.protectedLookup(call) {
		return shape{} // use the complete pre-conversion value when available
	}

	if _, typ := reader.concatInputs(call.Args); typ == cty.NilType {
		return shape{}
	}

	result := shape{use: call.Range().Ptr(), elements: []sourceExpr{}}

	for _, arg := range call.Args {
		part := reader.inspect(arg)
		for _, elem := range part.indexedElements {
			appendElement(&result, elem)
		}

		result.partialElements = result.partialElements || part.partialElements || part.elements == nil
		for _, elem := range part.unindexedElements {
			result.unindexedElements = append(result.unindexedElements, part.child(elem))
		}
	}

	return result
}

// With a tuple operand, concat preserves each input element's type. Lists of
// the same type also preserve it. For other lists return the operands with
// NilType: only the concrete concat result can establish their coerced values.
func (reader expressionReader) concatInputs(args []hclsyntax.Expression) ([]alternativeResults, cty.Type) {
	inputs := make([]alternativeResults, 0, len(args))

	var first cty.Type

	hasTuple, sameLists := false, true

	for _, arg := range args {
		input := reader.alternative(arg)
		if len(input.values) == 0 {
			return nil, cty.NilType
		}

		tuple := true

		for _, value := range input.values {
			typ := value.Type()
			if value.IsNull() || typ != cty.DynamicPseudoType && !typ.IsTupleType() && !typ.IsListType() {
				return nil, cty.NilType
			}

			if first == cty.NilType {
				first = typ
			}

			tuple = tuple && (typ.IsTupleType() || typ == cty.DynamicPseudoType && input.sequence != nil)
			sameLists = sameLists && typ.IsListType() && typ.Equals(first)
		}

		hasTuple = hasTuple || tuple

		inputs = append(inputs, input)
	}

	if hasTuple {
		return inputs, cty.DynamicPseudoType
	}

	if sameLists && len(inputs) > 0 {
		return inputs, first
	}

	return inputs, cty.NilType
}

// Row-by-row validity for a list or set is independent of order, length,
// and duplicates. Concatenating the possible rows from each operand avoids
// enumerating combinations of independent protected choices.
func (reader expressionReader) concatAlternatives(args []hclsyntax.Expression) alternativeResults {
	result := singleResult(cty.DynamicVal, false)

	inputs, typ := reader.concatInputs(args)
	if len(inputs) == 0 {
		return result
	}

	sequence := orderedRows{}
	guaranteed := true
	exact := make([]cty.Value, 0, len(inputs))

	for _, input := range inputs {
		guaranteed = guaranteed && input.guaranteed
		if v, ok := input.exactSequenceValue(); ok {
			exact = append(exact, v)
		}

		sequence = sequence.appendInput(input)
		if sequence == nil {
			return result
		}
	}

	if len(exact) == len(inputs) {
		return applyCollection(stdlib.ConcatFunc, exact, guaranteed)
	}

	if typ == cty.NilType {
		return result
	}

	result = singleResult(cty.UnknownVal(typ), guaranteed)
	result.sequence = sequence

	return result
}

func (reader expressionReader) merge(call *hclsyntax.FunctionCallExpr) shape {
	result := shape{complete: true, present: map[string]bool{}}
	args := call.Args

	if call.ExpandFinal {
		last := len(args) - 1
		final := args[last]
		args = args[:last]
		expanded := reader.inspect(final)
		result.restricted = expanded.restricted

		if expanded.elements == nil || expanded.unordered || expanded.partialElements {
			// An unknown tail can replace any earlier value. In particular,
			// expanding an empty marked collection can shed its mark in HCL.
			result.complete = false
			result.unknownUse = final.Range().Ptr()
			marked, unavailable := reader.inputProtection(final)
			result.restricted = result.restricted || marked || unavailable
		}

		if !expanded.unordered {
			for _, element := range slices.Backward(expanded.elements) {
				reader.prependMergeOperand(&result, expanded.child(element))
			}
		}
	}

	for _, arg := range slices.Backward(args) {
		reader.prependMergeOperand(&result, sourceExpr{expr: arg})
	}

	return result
}

func (reader expressionReader) prependMergeOperand(result *shape, source sourceExpr) {
	operand := reader.read(source)
	if !operand.complete {
		if result.complete {
			result.unknownUse = cmp.Or(source.use, source.expr.Range().Ptr())
		} else {
			result.unknownUse = nil
		}
	}

	for item := range operand.members {
		if item.literal && result.present[item.name] {
			continue
		}

		if !item.literal && (!result.complete || len(result.present) > 0) {
			continue
		}

		if !result.complete {
			// A known key still exists even if a later operand replaces its value.
			item.value = sourceExpr{}
		}

		result.items = append(result.items, item)
	}

	result.restricted = result.restricted || operand.restricted
	result.nonemptyChoice = result.nonemptyChoice || operand.nonemptyChoice

	maps.Copy(result.present, operand.present)
	result.complete = result.complete && operand.complete
}
