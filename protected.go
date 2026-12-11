package main

import (
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/zclconf/go-cty/cty"
)

// A computed result can lose the mark on the input that selected it. HCL
// object indexing unmarks the index, and can/try turn evaluation errors into
// unmarked values. Follow these decisions through locals before using the
// host's result as evidence of a name, a source range or an instance.
func (reader expressionReader) protectedLookup(expr hcl.Expression) bool {
	return reader.protectedLocalLookup(expr, map[string]bool{}, true)
}

func (reader expressionReader) protectedLocalLookup(expr hcl.Expression, seen map[string]bool, includeProvisional bool) bool {
	if hcljson.IsJSONExpression(expr) {
		return reader.anyJSONChild(expr, func(child hcl.Expression) bool { return reader.protectedLocalLookup(child, seen, includeProvisional) })
	}

	node, ok := expr.(hclsyntax.Node)
	if !ok {
		return false
	}

	var protected, unboundControl bool

	// A traversal inside a for expression may have the same spelling as a
	// public module or resource binding. Only the enclosing expression can
	// evaluate it in the scope of the comprehension's iterator.
	iteratorRefs := iteratorReferences{}
	control := reader
	control.eval = func(part hcl.Expression) (cty.Value, bool) {
		if iteratorRefs.usedBy(part) {
			return cty.NilVal, false
		}

		return reader.value(part)
	}

	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		if protected {
			return nil
		}

		switch part := child.(type) {
		case hclsyntax.ChildScope:
			iteratorRefs.add(part)
		case *hclsyntax.ForExpr:
			// An unresolved set element can move when its value becomes known.
			protected = includeProvisional && control.iteratesPartialSet(part.CollExpr)
		case *hclsyntax.SplatExpr:
			protected = includeProvisional && control.iteratesPartialSet(part.Source)
		case *hclsyntax.IndexExpr:
			key, known := control.value(part.Key)
			unboundControl = unboundControl || !known
			protected = known && key.IsMarked()
		case *hclsyntax.FunctionCallExpr:
			var unbound bool

			protected, unbound = control.callProtection(part, includeProvisional)
			unboundControl = unboundControl || unbound
		case *hclsyntax.ScopeTraversalExpr:
			if !iteratorRefs[part.Traversal[0].SourceRange()] {
				protected = reader.protectedLocal(part.Traversal, seen, includeProvisional)
			}
		}

		return nil
	})

	// Iterators inside a comprehension cannot be evaluated in isolation.
	// Without their binding, a protected external input or sensitive() call
	// could supply the index and lose its mark in HCL's object lookup.
	if protected || !unboundControl {
		return protected
	}

	marked, unavailable := reader.inputProtection(expr)

	return marked || unavailable
}

func (reader expressionReader) callProtection(call *hclsyntax.FunctionCallExpr, includeProvisional bool) (bool, bool) {
	switch strings.TrimPrefix(call.Name, "core::") {
	case "concat":
		return includeProvisional && reader.provisionalConcat(call), false
	case "reverse":
		return includeProvisional && reader.provisionalReverse(call), false
	case "try", "can":
		// A caught error can lose the marks of its operands.
		return reader.inputProtection(call)
	default:
		return false, false
	}
}

// concat can infer list(number) from a numeric list and a list whose
// element type is still dynamic. The concrete lists can unify to string,
// changing even an equality that the host has already folded.
func (reader expressionReader) provisionalConcat(call *hclsyntax.FunctionCallExpr) bool {
	provisional := false

	for _, arg := range call.Args {
		value, ok := reader.value(arg)
		if !ok || !value.Type().IsListType() {
			return false
		}

		provisional = provisional || value.Type().HasDynamicTypes() && !value.IsWhollyKnown()
	}

	return provisional
}

// The host can compute an index or predicate using cty's temporary order
// for a set with unknown members. Inspect each possible source operand
// before accepting that host result, including one supplied by expansion.
func (reader expressionReader) provisionalReverse(call *hclsyntax.FunctionCallExpr) bool {
	if !reader.unresolvedInputs(call, map[string]bool{}) {
		return false
	}

	span := call.Range()
	if reader.checkingOrder[span] {
		return true
	}

	if reader.checkingOrder == nil {
		reader.checkingOrder = map[hcl.Range]bool{}
	}

	reader.checkingOrder[span] = true
	defer delete(reader.checkingOrder, span)

	result := reader.withCollectionOperands(call, func(args []alternativeResults, _ bool) alternativeResults {
		return singleResult(cty.BoolVal(len(args) == 1 && slices.ContainsFunc(args[0].values, partialSet)), true)
	})

	value := result.value()

	return !value.RawEquals(cty.False)
}

func (reader expressionReader) iteratesPartialSet(source hcl.Expression) bool {
	value, ok := reader.value(source)

	return ok && partialSet(value)
}

// Every prefix of a traversal belongs to the same lexical binding.
type iteratorReferences map[hcl.Range]bool

func (refs iteratorReferences) add(scope hclsyntax.ChildScope) {
	for _, ref := range scope.Expr.Variables() {
		if _, bound := scope.LocalNames[ref.RootName()]; bound {
			refs[ref[0].SourceRange()] = true
		}
	}
}

func (refs iteratorReferences) usedBy(expr hcl.Expression) bool {
	if len(refs) == 0 {
		return false
	}

	for _, ref := range expr.Variables() {
		if refs[ref[0].SourceRange()] {
			return true
		}
	}

	return false
}

func (reader expressionReader) inputProtection(expr hcl.Expression) (bool, bool) {
	return reader.localInputProtection(expr, map[*hcl.Attribute]inputMarks{})
}

type inputMarks struct{ marked, unavailable bool }

func (reader expressionReader) localInputProtection(expr hcl.Expression, cache map[*hcl.Attribute]inputMarks) (bool, bool) {
	var unavailable bool

	typeRefs := map[hcl.Range]bool{}
	if reader.inspectInputSyntax(expr, typeRefs) {
		return true, false
	}

	for _, ref := range expr.Variables() {
		if typeRefs[ref.SourceRange()] {
			continue
		}

		if input := reader.variableDeclaration(ref); input != cty.NilVal && input.IsMarked() {
			return true, false
		}

		value, ok := reader.value(&hclsyntax.ScopeTraversalExpr{Traversal: ref, SrcRange: ref.SourceRange()})
		if ok && value.ContainsMarked() {
			return true, false
		}

		if ok && value.IsKnown() {
			continue
		}

		// A partial host value may lose the declaration's mark through a local.
		if _, local := reader.localAttribute(ref); local != nil {
			state := reader.localMarks(local, cache)
			if state.marked {
				return true, false
			}

			// A deferred local is deliberately withheld from the host. Its
			// authored inputs can still establish that a choice is public.
			if !ok && reader.module != nil && reader.module.deferred(local.Expr) {
				unavailable = unavailable || state.unavailable

				continue
			}
		}

		unavailable = unavailable || !ok && !reader.publicTraversalError(ref)
	}

	return false, unavailable
}

func (reader expressionReader) localMarks(local *hcl.Attribute, cache map[*hcl.Attribute]inputMarks) inputMarks {
	state, found := cache[local]
	if !found {
		cache[local] = inputMarks{unavailable: true} // A cycle cannot establish a public binding.
		state.marked, state.unavailable = reader.inModule().localInputProtection(local.Expr, cache)
		cache[local] = state
	}

	return state
}

// Type keywords within convert do not read a binding. A sensitive call
// protects the result even when evaluating its containing local is deferred.
func (reader expressionReader) inspectInputSyntax(expr hcl.Expression, typeRefs map[hcl.Range]bool) bool {
	if hcljson.IsJSONExpression(expr) {
		return reader.anyJSONChild(expr, func(child hcl.Expression) bool { return reader.inspectInputSyntax(child, typeRefs) })
	}

	node, ok := expr.(hclsyntax.Node)
	if !ok {
		return false
	}

	var marked bool

	_ = hclsyntax.VisitAll(node, func(child hclsyntax.Node) hcl.Diagnostics {
		call, ok := child.(*hclsyntax.FunctionCallExpr)
		if !ok {
			return nil
		}

		switch strings.TrimPrefix(call.Name, "core::") {
		case "sensitive":
			marked = true
		case "convert":
			if len(call.Args) != 2 || call.ExpandFinal || parseConstraint(call.Args[1]).typ == cty.NilType {
				return nil
			}

			for _, ref := range call.Args[1].Variables() {
				typeRefs[ref.SourceRange()] = true
			}
		}

		return nil
	})

	return marked
}

func (reader expressionReader) protectedLocal(ref hcl.Traversal, seen map[string]bool, includeProvisional bool) bool {
	local := reader.unvisitedLocal(ref, seen)

	return local != nil && reader.inModule().protectedLocalLookup(local.Expr, seen, includeProvisional)
}

func (reader expressionReader) unvisitedLocal(ref hcl.Traversal, seen map[string]bool) *hcl.Attribute {
	name, local := reader.localAttribute(ref)
	if local == nil || seen[name] {
		return nil
	}

	seen[name] = true

	return local
}

func (reader expressionReader) localAttribute(ref hcl.Traversal) (string, *hcl.Attribute) {
	if len(ref) >= 2 && ref.RootName() == "local" {
		if name, ok := ref[1].(hcl.TraverseAttr); ok {
			return name.Name, reader.locals[name.Name]
		}
	}

	return "", nil
}
