package main

import (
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
	return reader.protectedLocalLookup(expr, map[string]bool{})
}

func (reader expressionReader) protectedLocalLookup(expr hcl.Expression, seen map[string]bool) bool {
	if hcljson.IsJSONExpression(expr) {
		return reader.anyJSONChild(expr, func(child hcl.Expression) bool { return reader.protectedLocalLookup(child, seen) })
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
			protected = control.iteratesPartialSet(part.CollExpr)
		case *hclsyntax.SplatExpr:
			protected = control.iteratesPartialSet(part.Source)
		case *hclsyntax.IndexExpr:
			key, known := control.value(part.Key)
			unboundControl = unboundControl || !known
			protected = known && key.IsMarked()
		case *hclsyntax.FunctionCallExpr:
			name := strings.TrimPrefix(part.Name, "core::")
			if name == "can" || name == "try" {
				// Even a failing conversion has dependencies. Inspect its
				// inputs, since there may be no result value to inspect.
				var unbound bool

				protected, unbound = control.inputProtection(part)
				unboundControl = unboundControl || unbound
			}
		case *hclsyntax.ScopeTraversalExpr:
			if !iteratorRefs[part.Traversal[0].SourceRange()] {
				protected = reader.protectedLocal(part.Traversal, seen)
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
	return reader.localInputProtection(expr, map[string]bool{})
}

func (reader expressionReader) localInputProtection(expr hcl.Expression, seen map[string]bool) (bool, bool) {
	marked, typeRefs := protectionSyntax(expr)
	if marked {
		return true, false
	}

	unavailable := false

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

		// A partial host value may lose the declaration's mark through a local.
		if !ok || !value.IsKnown() {
			if local := reader.unvisitedLocal(ref, seen); local != nil {
				if marked, _ := reader.inModule().localInputProtection(local.Expr, seen); marked {
					return true, false
				}
			}
		}

		unavailable = unavailable || !ok && !reader.publicTraversalError(ref)
	}

	return false, unavailable
}

// The type argument to convert is syntax. Its keywords are not references
// to values, even when they occur inside a larger expression.
func protectionSyntax(expr hcl.Expression) (bool, map[hcl.Range]bool) {
	node, ok := expr.(hclsyntax.Node)
	if !ok {
		return false, nil
	}

	var (
		marked   bool
		typeRefs map[hcl.Range]bool
	)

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

			if typeRefs == nil {
				typeRefs = map[hcl.Range]bool{}
			}

			for _, ref := range call.Args[1].Variables() {
				typeRefs[ref.SourceRange()] = true
			}
		}

		return nil
	})

	return marked, typeRefs
}

func (reader expressionReader) protectedLocal(ref hcl.Traversal, seen map[string]bool) bool {
	local := reader.unvisitedLocal(ref, seen)

	return local != nil && reader.inModule().protectedLocalLookup(local.Expr, seen)
}

func (reader expressionReader) unvisitedLocal(ref hcl.Traversal, seen map[string]bool) *hcl.Attribute {
	if len(ref) < 2 || ref.RootName() != "local" {
		return nil
	}

	name, ok := ref[1].(hcl.TraverseAttr)
	if !ok || seen[name.Name] || reader.locals[name.Name] == nil {
		return nil
	}

	seen[name.Name] = true

	return reader.locals[name.Name]
}
