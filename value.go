package main

import (
	"maps"
	"slices"

	"github.com/hashicorp/hcl/v2"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/zclconf/go-cty/cty"
)

// A child of an evaluated object has a value but no separate source span.
// Its range is the consumer's and must not be sent to TFLint for reevaluation.
type evaluatedExpr struct{ hcl.Expression }

// A selected child retains its pre-conversion value even when the host cannot
// evaluate its source separately in the enclosing iterator's scope.
func (source sourceExpr) value(reader expressionReader) (cty.Value, bool) {
	if source.bound != cty.NilVal {
		return source.bound, true
	}

	return source.reader(reader).value(source.expr)
}

func (reader expressionReader) value(expr hcl.Expression) (cty.Value, bool) {
	if !reader.checkingHost && reader.foldedRecovery(expr) {
		return cty.DynamicVal, true
	}

	return reader.hostValue(expr)
}

// The observed host value can describe just one reachable try arm. A caller
// consuming it directly must establish which independent part it can use.
func (reader expressionReader) hostValue(expr hcl.Expression) (cty.Value, bool) {
	switch literal := expr.(type) {
	case evaluatedExpr, *possibleValues, *generatedGroup, *recoveredChild:
		value, _ := literal.Value(nil)

		return value, true
	case *hclext.BoundExpr:
		return literal.Val, true
	}

	if expr == nil || reader.eval == nil {
		return cty.NilVal, false
	}

	return reader.eval(expr)
}

// Supplement source evidence with the value before conversion. Asking TFLint
// to apply the target type here would already discard surplus keys.
func (reader expressionReader) withEvaluation(expr hcl.Expression, authored shape) shape {
	if authored.restricted || authored.complete || authored.elements != nil {
		return authored
	}

	value, ok := reader.value(expr)
	if !ok {
		return authored
	}

	return overlayShape(authored, value, expr.Range())
}

func overlayShape(authored shape, value cty.Value, span hcl.Range) shape {
	if authored.restricted {
		return authored
	}

	if value != cty.NilVal && !value.IsMarked() && value.IsKnown() {
		if value.IsNull() {
			// A known null contributes no members to merge.
			return shape{complete: true}
		}

		if value.Type().IsPrimitiveType() {
			return shape{}
		}
	}

	evaluated := shapeFromValue(value, span)
	if !evaluated.complete && evaluated.elements == nil {
		return authored
	}

	// A refined unknown set can contain nullable placeholder elements. Their
	// order cannot align additional evidence with authored alternatives.
	if authored.unordered && evaluated.unordered && !value.IsWhollyKnown() {
		return authored
	}

	evaluated.use = authored.use

	evaluated.scope = authored.scope
	if !evaluated.unordered && len(evaluated.elements) == len(authored.elements) {
		for i, elem := range authored.indexedElements {
			child, _ := evaluated.elements[i].expr.Value(nil)
			elem.bound = child
			evaluated.elements[i] = elem
		}
	}

	attachMemberSources(evaluated.items, authored)

	return evaluated
}

// Prefer the key's original range and surviving authored child expression.
// Evaluated values fill in keys or children that syntax alone could not prove.
func attachMemberSources(items []objectItem, authored shape) {
	indices := make(map[string]int, len(items))
	for i, member := range items {
		indices[member.name] = i
		if authored.unknownUse != nil && !authored.present[member.name] {
			items[i].keyRange = *authored.unknownUse
			items[i].value.use = authored.unknownUse
		}
	}

	for original := range authored.members {
		if i, found := indices[original.name]; found && original.literal {
			items[i].keyRange = original.keyRange
			if original.value.expr != nil {
				child, _ := items[i].value.expr.Value(nil)
				original.value.bound = child
				items[i].value = original.value
			}
		}
	}
}

func shapeFromValue(value cty.Value, span hcl.Range) shape {
	return collectionShape(value, span, func(_, val cty.Value) sourceExpr {
		return sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(val, span)}}
	})
}

// Marks on a collection can come from its keys. Never enumerate that
// collection. Marks on an individual field value leave its public name usable.
func collectionShape(value cty.Value, span hcl.Range, child func(key, val cty.Value) sourceExpr) shape {
	if value == cty.NilVal || value.IsMarked() || value.IsNull() {
		return shape{}
	}

	typ := value.Type()
	if !value.IsKnown() && !value.Range().DefinitelyNotNull() {
		return shape{}
	}

	result := shape{}
	addMember := func(name string, val cty.Value) {
		result.present[name] = true
		result.items = append(result.items, objectItem{
			name: name, literal: true, keyRange: span, value: child(cty.StringVal(name), val),
		})
	}

	switch {
	case typ.IsObjectType():
		result.complete = true
		result.present = make(map[string]bool, len(typ.AttributeTypes()))

		for _, name := range slices.Sorted(maps.Keys(typ.AttributeTypes())) {
			addMember(name, value.GetAttr(name))
		}
	case typ.IsMapType() && value.IsKnown():
		result.complete = true
		result.present = map[string]bool{}

		for it := value.ElementIterator(); it.Next(); {
			key, val := it.Element()
			addMember(key.AsString(), val)
		}
	case typ.IsTupleType():
		result.elements = make([]sourceExpr, typ.Length())
		for i := range result.elements {
			key := cty.NumberIntVal(int64(i))
			result.elements[i] = child(key, value.Index(key))
		}
	case (typ.IsListType() || typ.IsSetType()) && value.IsKnown():
		result.unordered = typ.IsSetType()
		result.elements = []sourceExpr{}

		for it := value.ElementIterator(); it.Next(); {
			key, val := it.Element()
			result.elements = append(result.elements, child(key, val))
		}
	}

	return result
}
