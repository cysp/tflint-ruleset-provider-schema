package main

import (
	"slices"

	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// The host can execute iterator functions unavailable to the local evaluator.
// Only reuse an output attributable to a fixed input. A folded try on another
// row can change that row's filter or body without changing this iteration.
func (reader expressionReader) stableHostRows(loop *hclsyntax.ForExpr, rows orderedRows) map[int]cty.Value {
	source, ok := reader.hostValue(loop.CollExpr)
	if !ok || !knownCollection(source) || !source.Type().IsTupleType() && !source.Type().IsListType() ||
		len(rows) != source.LengthInt() || source.ContainsMarked() ||
		slices.ContainsFunc(rows, func(row collectionRow) bool { return !row.required || row.unordered }) {
		return nil
	}

	host, ok := reader.hostValue(loop)
	if !ok || !knownCollection(host) || host.ContainsMarked() || !reader.stableIterationExpressions(loop) {
		return nil
	}

	inputs := source.AsValueSlice()
	groups := reader.inputGroups(loop, inputs)
	observed := map[int]cty.Value{}

	for name, indices := range groups {
		outputs := hostGroup(loop, host, name)
		for output, pos := range reader.hostPositions(loop, inputs, indices, outputs) {
			if pos < 0 {
				continue
			}

			index := indices[pos]
			row := rows[index].body

			value := row.value()
			if row.guaranteed && !row.hasChoices() && value.IsWhollyKnown() && value.RawEquals(inputs[index]) {
				observed[index] = outputs[output]
			}
		}
	}

	return observed
}

// Terraform orders object names lexically; grouping retains the original
// input order within each name. Match rows only within that same group.
func (reader expressionReader) inputGroups(loop *hclsyntax.ForExpr, inputs []cty.Value) map[string][]int {
	groups := map[string][]int{}

	for i, input := range inputs {
		name := ""

		if loop.KeyExpr != nil {
			scope := reader.iterationScope(loop, cty.NumberIntVal(int64(i)), input)

			var ok bool

			name, ok = scope.alternative(loop.KeyExpr).keyName()
			if !ok {
				return nil
			}
		}

		groups[name] = append(groups[name], i)
	}

	return groups
}

func hostGroup(loop *hclsyntax.ForExpr, host cty.Value, name string) []cty.Value {
	if loop.KeyExpr != nil {
		if !host.Type().IsObjectType() || !host.Type().HasAttribute(name) {
			return nil
		}

		host = host.GetAttr(name)
		if !loop.Group {
			return []cty.Value{host}
		}
	}

	if !knownCollection(host) || !host.Type().IsTupleType() {
		return nil
	}

	return host.AsValueSlice()
}

func (reader expressionReader) stableIterationExpressions(loop *hclsyntax.ForExpr) bool {
	// Only the iterator binding may differ. Module references, protected
	// selectors and deferred calls in the body or filter can change a result.
	projection := *loop
	projection.CollExpr = &hclsyntax.LiteralValueExpr{Val: cty.EmptyTupleVal}

	marked, missing := reader.inputProtection(&projection)

	return !marked && !missing && !reader.protectedLookup(&projection) && !reader.unresolvedInputs(&projection, map[string]bool{}) &&
		(reader.module == nil || !reader.module.deferred(&projection))
}

func (reader expressionReader) hostPositions(loop *hclsyntax.ForExpr, inputs []cty.Value, indices []int, outputs []cty.Value) []int {
	if len(outputs) == 0 {
		return nil
	}

	positions := make([]int, len(outputs))

	if len(outputs) == len(indices) {
		for i := range positions {
			positions[i] = i
		}
	} else {
		bodies := make([]cty.Value, len(indices))
		for pos, i := range indices {
			scope := reader.iterationScope(loop, cty.NumberIntVal(int64(i)), inputs[i])

			body, ok := scope.value(loop.ValExpr)
			if !ok || !body.IsWhollyKnown() || body.ContainsMarked() {
				return nil
			}

			bodies[pos] = body
		}

		positions = uniquePositions(bodies, outputs)
	}

	return positions
}

// Filtering preserves order. A surviving value has a unique supplying input
// exactly when matching the subsequence from either end gives the same index.
func uniquePositions(inputs, outputs []cty.Value) []int {
	positions := make([]int, len(outputs))
	next := 0

	for i, value := range outputs {
		for next < len(inputs) && !inputs[next].RawEquals(value) {
			next++
		}

		if next == len(inputs) {
			return nil
		}

		positions[i] = next
		next++
	}

	next = len(inputs) - 1
	for i := len(outputs) - 1; i >= 0; i-- {
		for !inputs[next].RawEquals(outputs[i]) {
			next--
		}

		if positions[i] != next {
			positions[i] = -1
		}

		next--
	}

	return positions
}
