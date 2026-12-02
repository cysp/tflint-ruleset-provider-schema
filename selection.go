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

// try returns the first argument that evaluates successfully, without a
// conditional's type unification. A protected conversion failure can change
// that winner. Include every possible result up to a known public success.
func (reader expressionReader) protectedTry(expr *hclsyntax.FunctionCallExpr) shape {
	var choices []sourceExpr

	for _, arg := range expr.Args {
		value, public := reader.alternative(arg)
		choices = append(choices, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(value, arg.Range())}})

		if public && value.IsWhollyKnown() {
			break
		}
	}

	result := reader.commonShape(choices, expr.Range())
	result.restricted = true

	return result
}

// Reading an unselected arm can itself fail on a protected input. Reconstruct
// literal containers without evaluating protected leaves. Other functions can
// contribute their real result when all their dependencies are public.
func (reader expressionReader) alternativeValue(expr hcl.Expression) cty.Value {
	value, _ := reader.alternative(expr)

	return value
}

// Only successful public evaluation can rule out later try arguments. An
// object's final values can be known even if an overwritten expression fails.
func (reader expressionReader) alternative(expr hcl.Expression) (cty.Value, bool) {
	marked, unavailable := reader.inputProtection(expr)
	if !marked && !unavailable && !reader.protectedLookup(expr) {
		if value, ok := reader.value(expr); ok && value.Type() != cty.DynamicPseudoType {
			return value, true
		}
	}

	return reader.reconstructAlternative(expr), false
}

func (reader expressionReader) reconstructAlternative(expr hcl.Expression) cty.Value {
	if hcljson.IsJSONExpression(expr) {
		if template, ok := reader.decodedTemplate(expr.Range()); ok && template != nil {
			// A JSON string denotes a local value only inside an interpolation.
			expr = template
		}
	}

	expr = unwrapValue(expr)

	if ref, ok := expr.(*hclsyntax.ScopeTraversalExpr); ok {
		return reader.partialLocal(ref.Traversal)
	}

	pairs, diags := hcl.ExprMap(expr)
	if !diags.HasErrors() {
		members := make(map[string]cty.Value, len(pairs))
		for _, pair := range pairs {
			name, ok := literalKey(pair.Key)
			if !ok {
				return cty.DynamicVal
			}

			members[name] = reader.alternativeValue(pair.Value)
		}

		return cty.ObjectVal(members)
	}

	list, diags := hcl.ExprList(expr)
	if !diags.HasErrors() {
		elements := make([]cty.Value, len(list))
		for i, elem := range list {
			elements[i] = reader.alternativeValue(elem)
		}

		return cty.TupleVal(elements)
	}

	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok && strings.TrimPrefix(call.Name, "core::") == "tomap" && len(call.Args) == 1 && !call.ExpandFinal {
		// tomap preserves the input's keys and converts the element values.
		value, err := convert.Convert(reader.alternativeValue(call.Args[0]), cty.Map(cty.DynamicPseudoType))
		if err == nil {
			return value
		}
	}

	return cty.DynamicVal
}

func (reader expressionReader) partialLocal(ref hcl.Traversal) cty.Value {
	if len(ref) < 2 || ref.RootName() != "local" {
		return cty.DynamicVal
	}

	name, ok := ref[1].(hcl.TraverseAttr)
	if !ok || reader.locals[name.Name] == nil {
		return cty.DynamicVal
	}

	definition := reader.locals[name.Name].Expr
	if reader.active[definition] {
		return cty.DynamicVal
	}

	if reader.active == nil {
		reader.active = map[hcl.Expression]bool{}
	}

	reader.active[definition] = true
	defer delete(reader.active, definition)

	if reader.moduleEval != nil {
		reader.eval = reader.moduleEval
	}

	value, _ := ref[2:].TraverseRel(reader.alternativeValue(definition))

	return value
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
	probe := hclsyntax.ConditionalExpr{
		TrueResult:  &hclsyntax.LiteralValueExpr{Val: left},
		FalseResult: &hclsyntax.LiteralValueExpr{Val: right},
	}

	var choices []sourceExpr

	for _, branch := range []bool{true, false} {
		if condition.IsKnown() && !condition.IsMarked() && condition.True() != branch {
			continue
		}

		probe.Condition = &hclsyntax.LiteralValueExpr{Val: cty.BoolVal(branch)}

		value, diags := probe.Value(nil)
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
