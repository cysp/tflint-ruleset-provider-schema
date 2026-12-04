package main

import (
	"math"

	"github.com/hashicorp/hcl/v2"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

// Rows follow Terraform's tuple order or, for values(object), its key order.
// A required row survives every successful evaluation. An optional row makes
// the positions of all later rows uncertain, even when they must survive.
type collectionRow struct {
	body     alternativeResults
	required bool
}
type orderedRows []collectionRow

func (rows orderedRows) at(index int64) (alternativeResults, bool) {
	for i, row := range rows {
		if !row.required {
			break
		}

		if int64(i) == index {
			return row.body, true
		}
	}

	return alternativeResults{}, false
}

func (rows orderedRows) possibleElements() []cty.Value {
	var elements []cty.Value
	for _, row := range rows {
		elements = append(elements, row.body.values...)
	}

	return elements
}

func (rows orderedRows) shape(span hcl.Range) shape {
	if rows == nil {
		return shape{}
	}

	result := shape{elements: []sourceExpr{}, restricted: true}

	for _, row := range rows {
		if !row.required {
			result.partialElements = true

			continue
		}

		appendElement(&result, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(row.body.value(), span)}})
	}

	return result
}

// values preserves the object members, including marks on their payloads.
func (input alternativeResults) objectValues() alternativeResults {
	if len(input.values) == 0 {
		return input
	}

	if input.objectRows != nil {
		result := singleResult(cty.DynamicVal, input.guaranteed)
		result.sequence = input.objectRows

		return result
	}

	value := input.value()
	if !knownCollection(value) || !value.Type().IsObjectType() && !value.Type().IsMapType() {
		return singleResult(cty.DynamicVal, false)
	}

	list, err := stdlib.ValuesFunc.Call([]cty.Value{value})
	if err != nil {
		return singleResult(cty.DynamicVal, false)
	}

	return singleResult(list, input.guaranteed)
}

func (input alternativeResults) onlyElement() alternativeResults {
	if len(input.values) == 0 {
		return input
	}

	if input.sequence != nil {
		if len(input.sequence) == 1 && input.sequence[0].required {
			child := input.sequence[0].body
			child.guaranteed = child.guaranteed && input.guaranteed

			return child
		}
	} else if value := input.value(); knownCollection(value) && (value.Type().IsTupleType() || value.Type().IsListType()) && value.LengthInt() == 1 {
		return input.traverse(hcl.Traversal{hcl.TraverseIndex{Key: cty.Zero}})
	}

	return singleResult(cty.DynamicVal, false)
}

// concat preserves each operand's order. A position is mandatory only when
// it occurs in every possible input.
func (rows orderedRows) appendInput(input alternativeResults) orderedRows {
	if input.sequence != nil {
		return append(rows, input.sequence...)
	}

	if len(input.values) == 0 {
		return nil
	}

	shortest, longest := math.MaxInt, 0

	for _, value := range input.values {
		if !knownCollection(value) {
			return nil
		}

		length := value.LengthInt()
		shortest, longest = min(shortest, length), max(longest, length)
	}

	for i := range longest {
		step := hcl.Traversal{hcl.TraverseIndex{Key: cty.NumberIntVal(int64(i))}}
		rows = append(rows, collectionRow{body: input.traverse(step), required: i < shortest})
	}

	return rows
}
