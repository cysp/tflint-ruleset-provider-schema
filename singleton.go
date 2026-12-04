package main

import (
	"cmp"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// A singleton keyed and selected by the same public input returns its one
// member whenever construction succeeds. A nullable input still permits
// failure. Following a local changes the lexical scope back to the module.
func (reader expressionReader) singletonMember(expr hcl.Expression) (sourceExpr, bool) {
	var (
		collection, selector hcl.Expression
		use                  *hcl.Range
	)

	switch part := expr.(type) {
	case *hclsyntax.IndexExpr:
		collection, selector = part.Collection, part.Key
	case *hclsyntax.FunctionCallExpr:
		if strings.TrimPrefix(part.Name, "core::") != "lookup" || part.ExpandFinal || len(part.Args) < 2 || len(part.Args) > 3 {
			return sourceExpr{}, false
		}
		// lookup evaluates the default even when the key is present.
		if len(part.Args) == 3 && !reader.alternative(part.Args[2]).guaranteed {
			return sourceExpr{}, false
		}

		collection, selector = part.Args[0], part.Args[1]
		use = expr.Range().Ptr()
	default:
		return sourceExpr{}, false
	}

	key, ok := reader.value(selector)
	if ok && (key.IsMarked() || key.IsKnown()) {
		return sourceExpr{}, false
	}

	name, nonNull := reader.publicKeyInput(selector, map[hcl.Expression]bool{})
	if name == (symbolicKey{}) {
		return sourceExpr{}, false
	}

	table := reader.resolveAlias(collection)
	scope := table.reader(reader)

	entry := singletonEntry(table.expr)
	if entry.Key == nil {
		return sourceExpr{}, false
	}

	if _, zipped := table.expr.(*hclsyntax.FunctionCallExpr); zipped && use == nil {
		use = collection.Range().Ptr()
	}

	stored, _ := scope.publicKeyInput(entry.Key, map[hcl.Expression]bool{})
	if stored != name {
		return sourceExpr{}, false
	}

	if table.use != nil {
		use = expr.Range().Ptr()
	}

	return sourceExpr{expr: entry.Value, scope: table.scope, use: use}, nonNull
}

// A literal singleton values tuple retains its element's type in zipmap.
func singletonEntry(expr hcl.Expression) hcl.KeyValuePair {
	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok {
		if strings.TrimPrefix(call.Name, "core::") != "zipmap" || call.ExpandFinal || len(call.Args) != 2 {
			return hcl.KeyValuePair{}
		}

		keys, _ := hcl.ExprList(call.Args[0])

		rows, _ := hcl.ExprList(call.Args[1])
		if len(keys) == 1 && len(rows) == 1 {
			return hcl.KeyValuePair{Key: keys[0], Value: rows[0]}
		}

		return hcl.KeyValuePair{}
	}

	pairs, _ := hcl.ExprMap(expr)
	if len(pairs) != 1 {
		return hcl.KeyValuePair{}
	}

	key, ok := pairs[0].Key.(*hclsyntax.ObjectConsKeyExpr)
	if !ok {
		return hcl.KeyValuePair{}
	}

	if _, traversal := key.Wrapped.(*hclsyntax.ScopeTraversalExpr); traversal && !key.ForceNonLiteral {
		return hcl.KeyValuePair{} // HCL requires parentheses around a traversal used as a key.
	}

	return hcl.KeyValuePair{Key: key.Wrapped, Value: pairs[0].Value}
}

// A public primitive key need not have a known spelling to establish that
// values() returns exactly one row whenever construction succeeds.
func (reader expressionReader) singletonObject(expr hcl.Expression) alternativeResults {
	entry := singletonEntry(expr)
	if entry.Key != nil {
		name, nonNull := reader.publicKeyInput(entry.Key, map[hcl.Expression]bool{})
		if name != (symbolicKey{}) {
			body := reader.alternative(entry.Value)
			if len(body.values) == 0 {
				return body
			}

			result := singleResult(cty.DynamicVal, nonNull && body.guaranteed)
			result.objectRows = orderedRows{{body: body, required: true}}

			return result
		}
	}

	return singleResult(cty.DynamicVal, false)
}

// Check the recovered value's compatibility before presenting its keys.
// An explicit conversion can be skipped if a nullable key makes its operand fail.
func (reader expressionReader) conversionSource(source sourceExpr) sourceExpr {
	value, ok := source.value(reader)
	if ok {
		source.bound = value
		if value.IsKnown() {
			return source
		}
	}

	original := reader.resolveAlias(source.expr)
	scope := original.reader(reader)

	member, nonNull := scope.singletonMember(original.expr)
	if member.expr == nil {
		return source
	}

	if reader.explicit && !nonNull {
		return sourceExpr{}
	}

	member.use = cmp.Or(source.use, original.use, member.use)

	return member
}

// Separate occurrences of a variable or its lowercase string denote the same
// key, including through local aliases.
type symbolicKey struct {
	variable string
	lower    bool
}

func (reader expressionReader) publicKeyInput(expr hcl.Expression, seen map[hcl.Expression]bool) (symbolicKey, bool) {
	source := reader.resolveAlias(expr)

	scope := source.reader(reader)
	if seen[source.expr] {
		return symbolicKey{}, false
	}

	seen[source.expr] = true
	if call, ok := source.expr.(*hclsyntax.FunctionCallExpr); ok && strings.TrimPrefix(call.Name, "core::") == "lower" && !call.ExpandFinal && len(call.Args) == 1 {
		key, nonNull := scope.publicKeyInput(call.Args[0], seen)
		if key != (symbolicKey{}) {
			key.lower = true
		}

		return key, nonNull
	}

	ref, diags := hcl.AbsTraversalForExpr(source.expr)
	if diags.HasErrors() || len(ref) != 2 {
		return symbolicKey{}, false
	}

	input := scope.variableDeclaration(ref)
	if input == cty.NilVal || input.IsMarked() || !input.Type().IsPrimitiveType() {
		return symbolicKey{}, false
	}

	value, ok := scope.value(source.expr)
	if ok && (value.IsMarked() || value.IsNull()) {
		return symbolicKey{}, false
	}

	name, ok := ref[1].(hcl.TraverseAttr)
	if !ok {
		return symbolicKey{}, false
	}

	return symbolicKey{variable: name.Name}, input.Range().DefinitelyNotNull()
}

func (reader expressionReader) resolveAlias(expr hcl.Expression) sourceExpr {
	source := sourceExpr{expr: unwrapValue(expr)}
	seen := map[string]bool{}

	for {
		ref, diags := hcl.AbsTraversalForExpr(source.expr)
		if diags.HasErrors() || len(ref) != 2 {
			return source
		}

		local := reader.unvisitedLocal(ref, seen)
		if local == nil {
			return source
		}

		reader = reader.inModule()
		source = sourceExpr{expr: unwrapValue(local.Expr), scope: &reader, use: expr.Range().Ptr()}
	}
}
