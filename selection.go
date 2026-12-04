package main

import (
	"maps"
	"math/big"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/terraform/lang/marks"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

func (reader expressionReader) traverse(source shape, steps hcl.Traversal, span hcl.Range) shape {
	shared := source.use != nil
	restricted := false

	for _, step := range steps {
		restricted = restricted || source.restricted

		switch selector := step.(type) {
		case hcl.TraverseAttr:
			source = reader.read(source.member(cty.NormalizeString(selector.Name)))
		case hcl.TraverseIndex:
			source = reader.selectKey(source, selector.Key, span)
		default:
			return shape{}
		}
	}

	source.restricted = source.restricted || restricted

	if shared {
		source.use = span.Ptr()
	}

	return source
}

func (source shape) member(name string) sourceExpr {
	for item := range source.members {
		if item.literal && item.name == name {
			return item.value
		}
	}

	return sourceExpr{}
}

// A validated JSON interpolation can have a selector whose own value is
// unavailable. Every feasible selection must then agree on a discarded key.
func (reader expressionReader) selectorValue(expr hcl.Expression) (cty.Value, bool) {
	value, ok := reader.value(expr)

	// A host binding can resolve the whole argument when this selector
	// cannot be evaluated on its own (an iterator or decoded JSON string).
	// Protect its alternatives before any such binding can refine the shape.
	protected := reader.protectedLookup(expr)

	if !ok {
		marked, unavailable := reader.inputProtection(expr)
		protected = protected || marked || unavailable
	}

	if protected {
		return cty.DynamicVal.Mark(marks.Sensitive), true
	}

	if reader.template != nil && reader.template.span.Overlaps(expr.Range()) && (!ok || !value.IsKnown()) {
		reader.template.unknownSelector = true

		if !ok {
			return cty.DynamicVal, true
		}
	}

	return value, ok
}

// try returns the first successful argument. A protected input can change
// which arguments fail, so only public evidence can exclude an alternative.
func (reader expressionReader) tryResults(call *hclsyntax.FunctionCallExpr) alternativeResults {
	var results alternativeResults

	for _, arg := range call.Args {
		if reader.evaluationEvidence(arg) == evaluationError {
			continue
		}

		arm := reader.alternative(arg)
		results.values = append(results.values, arm.values...)

		if arm.guaranteed {
			results.guaranteed = true

			break
		}
	}

	return results
}

// values contains the public evidence for each possible result. guaranteed
// means public evidence establishes that evaluation produces a value.
type alternativeResults struct {
	values     []cty.Value
	guaranteed bool
}

func singleResult(value cty.Value, guaranteed bool) alternativeResults {
	return alternativeResults{values: []cty.Value{value}, guaranteed: guaranteed}
}

// A containing expression can use one value directly. Keep multiple possible
// results opaque when the containing operation cannot be applied to each one.
func (results alternativeResults) value() cty.Value {
	if len(results.values) == 1 {
		return results.values[0]
	}

	return cty.DynamicVal
}

func (reader expressionReader) protectedTry(call *hclsyntax.FunctionCallExpr) shape {
	results := reader.tryResults(call)
	if !results.guaranteed {
		return shape{restricted: true}
	}

	span := call.Range()
	choices := make([]sourceExpr, 0, len(results.values))

	for _, value := range results.values {
		choices = append(choices, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(value, span)}})
	}

	result := reader.commonShape(choices, span)
	result.restricted = true

	return result
}

func (reader expressionReader) alternativeValue(expr hcl.Expression) cty.Value {
	return reader.alternative(expr).value()
}

func (reader expressionReader) alternative(expr hcl.Expression) alternativeResults {
	marked, unavailable := reader.inputProtection(expr)
	if !marked && !unavailable && !reader.protectedLookup(expr) {
		if value, ok := reader.value(expr); ok && value.Type() != cty.DynamicPseudoType {
			return singleResult(value, value.IsWhollyKnown())
		}
	}

	return reader.reconstructAlternative(expr)
}

func (reader expressionReader) reconstructAlternative(expr hcl.Expression) alternativeResults {
	if hcljson.IsJSONExpression(expr) {
		if template, ok := reader.decodedTemplate(expr.Range()); ok && template != nil {
			expr = template
		}
	}

	expr = unwrapValue(expr)

	switch part := expr.(type) {
	case *hclsyntax.ScopeTraversalExpr:
		return reader.referenceAlternatives(part)
	case *hclsyntax.RelativeTraversalExpr:
		return reader.alternative(part.Source).traverse(part.Traversal)
	case *hclsyntax.IndexExpr:
		return reader.indexAlternatives(part)
	case *hclsyntax.ForExpr:
		return reader.forAlternatives(part)
	case *hclsyntax.ConditionalExpr:
		return reader.conditionalAlternatives(part)
	}

	pairs, diags := hcl.ExprMap(expr)
	if !diags.HasErrors() {
		members := make(map[string]cty.Value, len(pairs))
		guaranteed := true

		for _, pair := range pairs {
			name, ok := reader.objectKey(pair.Key)
			if !ok {
				return singleResult(cty.DynamicVal, false)
			}

			child := reader.alternative(pair.Value)
			if len(child.values) == 0 {
				return child
			}

			members[name] = child.value()
			guaranteed = guaranteed && child.guaranteed
		}

		return singleResult(cty.ObjectVal(members), guaranteed)
	}

	list, diags := hcl.ExprList(expr)
	if !diags.HasErrors() {
		elements := make([]cty.Value, len(list))
		guaranteed := true

		for i, elem := range list {
			child := reader.alternative(elem)
			if len(child.values) == 0 {
				return child
			}

			elements[i] = child.value()
			guaranteed = guaranteed && child.guaranteed
		}

		return singleResult(cty.TupleVal(elements), guaranteed)
	}

	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok {
		return reader.functionAlternatives(call)
	}

	return singleResult(cty.DynamicVal, false)
}

func (reader expressionReader) indexAlternatives(expr *hclsyntax.IndexExpr) alternativeResults {
	key := reader.alternative(expr.Key)
	if len(key.values) == 0 {
		return key
	}

	collection := reader.alternative(expr.Collection)
	if len(collection.values) == 0 {
		return collection
	}

	value := key.value()
	if !key.guaranteed || !value.IsKnown() || value.ContainsMarked() {
		return singleResult(cty.DynamicVal, false)
	}

	return collection.traverse(hcl.Traversal{hcl.TraverseIndex{Key: value, SrcRange: expr.BracketRange}})
}

func (reader expressionReader) functionAlternatives(call *hclsyntax.FunctionCallExpr) alternativeResults {
	name := strings.TrimPrefix(call.Name, "core::")
	switch name {
	case "merge":
		return reader.collectionCall(call, stdlib.MergeFunc)
	case "reverse":
		return reader.collectionCall(call, stdlib.ReverseListFunc)
	}

	if call.ExpandFinal {
		return singleResult(cty.DynamicVal, false)
	}

	switch name {
	case "try":
		return reader.tryResults(call)
	case "sensitive":
		if len(call.Args) == 1 {
			// Marking a successful argument cannot fail. Its contents stay opaque.
			arg := reader.alternative(call.Args[0])
			if len(arg.values) == 0 {
				return arg
			}

			opaque := cty.UnknownVal(arg.value().Type()).Mark(marks.Sensitive)

			return singleResult(opaque, arg.guaranteed)
		}
	case "tomap":
		if len(call.Args) == 1 {
			value, err := convert.Convert(reader.alternativeValue(call.Args[0]), cty.Map(cty.DynamicPseudoType))
			if err == nil {
				// Unknown elements can still fail the common element conversion.
				return singleResult(value, false)
			}
		}
	}

	return singleResult(cty.DynamicVal, false)
}

func (reader expressionReader) collectionCall(call *hclsyntax.FunctionCallExpr, operation function.Function) alternativeResults {
	args := make([]cty.Value, 0, len(call.Args))
	guaranteed := true

	for i, arg := range call.Args {
		input := reader.alternative(arg)
		if len(input.values) == 0 {
			return input
		}

		value := input.value()
		guaranteed = guaranteed && input.guaranteed

		if call.ExpandFinal && i == len(call.Args)-1 {
			typ := value.Type()
			if !knownCollection(value) || typ.IsMapType() || typ.IsObjectType() || typ.IsSetType() && !value.IsWhollyKnown() {
				return singleResult(cty.DynamicVal, false)
			}

			args = append(args, value.AsValueSlice()...)
		} else {
			args = append(args, value)
		}
	}

	for _, arg := range args {
		guaranteed = guaranteed && arg.IsKnown() && !arg.IsMarked()
	}

	value, err := operation.Call(args)
	if err != nil {
		return singleResult(cty.DynamicVal, false)
	}

	return singleResult(value, guaranteed)
}

func (reader expressionReader) referenceAlternatives(expr *hclsyntax.ScopeTraversalExpr) alternativeResults {
	const bindingSteps = 2 // Terraform namespace and name.

	ref := expr.Traversal
	if len(ref) < bindingSteps {
		return singleResult(cty.DynamicVal, false)
	}

	name, ok := ref[1].(hcl.TraverseAttr)
	if !ok {
		return singleResult(cty.DynamicVal, false)
	}

	if ref.RootName() == "var" && len(ref) == bindingSteps {
		input, declared := reader.variables[name.Name]
		if _, bound := reader.value(expr); bound && declared {
			// Reading a declared input succeeds independently of its contents.
			return singleResult(input.Mark(marks.Sensitive), true)
		}
	}

	if ref.RootName() != "local" || reader.locals[name.Name] == nil {
		return singleResult(cty.DynamicVal, false)
	}

	definition := reader.locals[name.Name].Expr
	if reader.active[definition] {
		return singleResult(cty.DynamicVal, false)
	}

	if reader.active == nil {
		reader.active = map[hcl.Expression]bool{}
	}

	reader.active[definition] = true
	defer delete(reader.active, definition)

	return reader.inModule().alternative(definition).traverse(ref[bindingSteps:])
}

// A step may succeed, always fail, or depend on an unknown or protected
// container. Only a proven failure removes a possible result.
func (results alternativeResults) traverse(steps hcl.Traversal) alternativeResults {
	if len(steps) == 0 {
		return results
	}

	selected := alternativeResults{guaranteed: results.guaranteed}

	for _, value := range results.values {
		child, evidence := traversePublic(value, steps)
		selected.guaranteed = selected.guaranteed && evidence == possibleValue

		if evidence != evaluationError {
			selected.values = append(selected.values, child)
		}
	}

	return selected
}

func (reader expressionReader) selectKey(source shape, key cty.Value, span hcl.Range) shape {
	if key == cty.NilVal || key.IsNull() || source.unordered {
		return shape{}
	}

	want := cty.String
	if source.elements != nil {
		want = cty.Number
	}

	key, err := convert.Convert(key, want)
	if err != nil {
		return shape{}
	}

	if key.IsMarked() || !key.IsKnown() {
		// A secret selector cannot determine which public key appears in CI.
		// A key present in every possible result is independent of the selector.
		if (source.elements == nil && !source.complete) || source.partialElements {
			return shape{}
		}

		var choices []sourceExpr
		for _, elem := range source.indexedElements {
			choices = append(choices, elem)
		}

		for item := range source.members {
			choices = append(choices, item.value)
		}

		if key.IsMarked() {
			for i, choice := range choices {
				if choice.expr != nil {
					value := choice.reader(reader).alternativeValue(choice.expr)
					choices[i] = sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(value, span)}}
				}
			}
		}

		return reader.commonShape(choices, span)
	}

	if source.elements == nil {
		return reader.read(source.member(key.AsString()))
	}

	index, acc := key.AsBigFloat().Int64()
	if acc != big.Exact || index < 0 || index >= int64(len(source.elements)) {
		return shape{}
	}

	return reader.read(source.child(source.elements[index]))
}

// HCL unifies the result types before selecting a branch. An opaque arm
// cannot establish what coercion HCL would apply to its sibling.
func (reader expressionReader) conditionalAlternatives(expr *hclsyntax.ConditionalExpr) alternativeResults {
	guard := reader.alternative(expr.Condition)
	condition, err := convert.Convert(guard.value(), cty.Bool)

	if !guard.guaranteed || err != nil || !condition.IsKnown() || condition.IsNull() || condition.IsMarked() {
		return singleResult(cty.DynamicVal, false)
	}

	left := reader.alternative(expr.TrueResult)
	right := reader.alternative(expr.FalseResult)

	for _, arm := range []alternativeResults{left, right} {
		value := arm.value()
		if !arm.guaranteed || value.Type().HasDynamicTypes() && !value.IsWhollyKnown() {
			return singleResult(cty.DynamicVal, false)
		}
	}

	selected := left
	if !condition.True() {
		selected = right
	}

	value, diags := conditionalValue(condition, left.value(), right.value())
	if diags.HasErrors() {
		return singleResult(cty.DynamicVal, false)
	}

	sourceType := selected.value().Type()
	certain := value.IsWhollyKnown() || sourceType.Equals(value.Type()) || convert.GetConversion(sourceType, value.Type()) != nil

	return singleResult(value, certain)
}

func conditionalValue(condition, left, right cty.Value) (cty.Value, hcl.Diagnostics) {
	probe := hclsyntax.ConditionalExpr{
		Condition:   &hclsyntax.LiteralValueExpr{Val: condition},
		TrueResult:  &hclsyntax.LiteralValueExpr{Val: left},
		FalseResult: &hclsyntax.LiteralValueExpr{Val: right},
	}

	return probe.Value(nil)
}

func (reader expressionReader) conditional(expr *hclsyntax.ConditionalExpr) shape {
	condition, ok := reader.selectorValue(expr.Condition)
	if !ok || condition == cty.NilVal || condition.IsNull() {
		return shape{}
	}

	condition, err := convert.Convert(condition, cty.Bool)
	if err != nil {
		return shape{}
	}

	unresolved := condition.IsMarked() || !condition.IsKnown()

	var left, right cty.Value

	if unresolved {
		left = reader.alternativeValue(expr.TrueResult)
		right = reader.alternativeValue(expr.FalseResult)
	} else {
		var okLeft, okRight bool

		left, okLeft = reader.value(expr.TrueResult)
		right, okRight = reader.value(expr.FalseResult)

		if !okLeft || !okRight {
			return shape{}
		}
	}

	// HCL unifies the arms before selecting one. Obtain the result of each
	// feasible arm using HCL's own conditional conversions (including marks).
	var choices []sourceExpr

	for _, branch := range []bool{true, false} {
		if condition.IsKnown() && !condition.IsMarked() && condition.True() != branch {
			continue
		}

		value, diags := conditionalValue(cty.BoolVal(branch), left, right)
		if diags.HasErrors() {
			return shape{restricted: condition.IsMarked()}
		}

		if unresolved {
			choices = append(choices, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(value, expr.Range())}})

			continue
		}

		origin := expr.FalseResult
		if branch {
			origin = expr.TrueResult
		}

		choices = append(choices, sourceExpr{expr: hclext.BindValue(value, origin)})
	}

	if len(choices) == 1 {
		return reader.read(choices[0])
	}

	result := reader.commonShape(choices, expr.Range())
	result.restricted = result.restricted || condition.IsMarked()

	return result
}

// Nested choices remain lazy: the provider schema decides which children need
// inspection. No individual alternative owns a finding shared by all of them.
type possibleValues struct {
	hcl.Expression

	options []sourceExpr
}

func (reader expressionReader) commonShape(choices []sourceExpr, span hcl.Range) shape {
	if len(choices) == 0 {
		return shape{}
	}

	shapes := make([]shape, len(choices))
	for i, choice := range choices {
		shapes[i] = reader.read(choice)
	}

	result := commonMembers(shapes, span)
	first := shapes[0]

	// A prefix common to all sequences exists even when the precise length
	// is unknown. It is safe to inspect each such element independently.
	if first.elements == nil {
		return result
	}

	length := len(first.elements)
	for _, candidate := range shapes {
		if candidate.elements == nil {
			return result
		}

		result.unordered = result.unordered || candidate.unordered
		result.partialElements = result.partialElements || candidate.partialElements || len(candidate.elements) != len(first.elements)
		length = min(length, len(candidate.elements))
	}

	result.elements = make([]sourceExpr, length)
	for i := range length {
		options := make([]sourceExpr, len(shapes))
		for j, candidate := range shapes {
			options[j] = candidate.child(candidate.elements[i])
		}

		result.elements[i].expr = &possibleValues{hcl.StaticExpr(cty.DynamicVal, span), options}
	}

	return result
}

func commonMembers(shapes []shape, span hcl.Range) shape {
	first := shapes[0]

	result := shape{present: map[string]bool{}, complete: first.complete, use: span.Ptr()}

	result.restricted = first.restricted
	result.nonemptyChoice = first.hasElement()

	for _, candidate := range shapes[1:] {
		result.restricted = result.restricted || candidate.restricted
		result.complete = result.complete && candidate.complete && maps.Equal(first.present, candidate.present)
		result.nonemptyChoice = result.nonemptyChoice && candidate.hasElement()
	}

	// Index the candidates once. Nested member values are read only if the
	// same literal name exists in every candidate.
	values := map[string][]sourceExpr{}

	for i, candidate := range shapes {
		for item := range candidate.members {
			if item.literal && len(values[item.name]) == i {
				values[item.name] = append(values[item.name], item.value)
			}
		}
	}

	for item := range first.members {
		options := values[item.name]
		if item.literal && len(options) == len(shapes) {
			result.present[item.name] = true
			item.value = sourceExpr{expr: &possibleValues{hcl.StaticExpr(cty.DynamicVal, span), options}}
			result.items = append(result.items, item)
		}
	}

	return result
}
