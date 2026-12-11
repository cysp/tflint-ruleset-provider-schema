package main

import (
	"iter"
	"maps"
	"math"
	"strings"
	"sync"
	"unicode"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/terraform-linters/tflint-plugin-sdk/terraform/lang/marks"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"github.com/zclconf/go-cty/cty/function/stdlib"
	"github.com/zclconf/go-cty/cty/gocty"
)

// TFLint's EvaluateExpr operates in module scope. Iterators belong to an
// individual resource or dynamic block and are inherited by its descendants.
type evaluationScope struct {
	hasInputValidation   bool // a validation can constrain other variables through locals
	requireValueEvidence bool // a placeholder for an unevaluated expression cannot establish a value
	module               func(hcl.Expression) (cty.Value, bool)
	files                map[string]*hcl.File
	deferredLocals       map[string]bool
	foldedLocals         map[string]localRecovery
	nativeVariables      func() map[string]hcl.Traversal
	locals               hcl.Attributes
	variables            map[string]cty.Value
	iterators            map[string]cty.Value
	unbound              bool // the enclosing expansion could have sampled or disclosed a selector
}

func moduleScope(runner tflint.Runner, mod module) evaluationScope {
	cache := map[hcl.Range]cty.Value{}

	evaluate := func(expr hcl.Expression) (cty.Value, bool) {
		span := expr.Range()

		file := mod.files[span.Filename]
		if file == nil || !span.CanSliceBytes(file.Bytes) ||
			strings.HasSuffix(span.Filename, ".json") && !hcljson.IsJSONExpression(expr) {
			// The SDK reparses the bytes at the range. Decoded JSON template
			// fragments are native HCL expressions with synthetic positions.
			return cty.NilVal, false
		}

		if value, found := cache[span]; found {
			return value, value != cty.NilVal
		}

		var value cty.Value

		err := runner.EvaluateExpr(expr, &value, nil)
		if err != nil {
			value = cty.NilVal
		}

		cache[span] = value

		return value, value != cty.NilVal
	}

	return evaluationScope{
		hasInputValidation: mod.hasInputValidation,
		module:             evaluate,
		files:              mod.files,
		locals:             mod.locals,
		variables:          mod.variables,
		deferredLocals:     map[string]bool{},
		foldedLocals:       map[string]localRecovery{},
		nativeVariables: sync.OnceValue(func() map[string]hcl.Traversal {
			refs := map[string]hcl.Traversal{}

			for _, local := range mod.locals {
				if strings.HasSuffix(local.Expr.Range().Filename, ".json") {
					continue
				}

				for _, ref := range local.Expr.Variables() {
					if len(ref) >= 2 && ref.RootName() == "var" {
						if name, ok := ref[1].(hcl.TraverseAttr); ok {
							refs[name.Name] = ref[:2]
						}
					}
				}
			}

			return refs
		}),
	}
}

func (scope evaluationScope) reader() expressionReader {
	return expressionReader{requireValueEvidence: scope.requireValueEvidence, eval: scope.evaluate, module: &scope, variables: scope.variables, files: scope.files, locals: scope.locals, resolved: map[string]shape{}}
}

// Local definitions see the original module namespaces even when their use
// is nested inside an iterator called var or local.
func (reader expressionReader) inModule() expressionReader {
	if reader.module != nil {
		reader.eval = reader.module.evaluate
		reader.locals = reader.module.locals
		reader.variables = reader.module.variables
	}

	return reader
}

func (reader expressionReader) shadowedBy(iterators map[string]cty.Value) expressionReader {
	if _, shadowed := iterators["local"]; shadowed {
		reader.locals = nil
	}

	if _, shadowed := iterators["var"]; shadowed {
		reader.variables = nil
	}

	return reader
}

func (scope evaluationScope) withIterator(name string, value cty.Value) evaluationScope {
	bindings := make(map[string]cty.Value, len(scope.iterators)+1)
	maps.Copy(bindings, scope.iterators)

	bindings[name] = value
	scope.iterators = bindings

	return scope
}

func (scope evaluationScope) dependsOnIterator(expr hcl.Expression) bool {
	if len(scope.iterators) == 0 {
		return false
	}

	for _, ref := range expr.Variables() {
		if scope.bindsIterator(ref.RootName(), expr) {
			return true
		}
	}

	return false
}

func (scope evaluationScope) bindsIterator(name string, expr hcl.Expression) bool {
	if _, found := scope.iterators[name]; !found {
		return false
	}

	// A shared local's children may be read lazily from its consumer.
	// They still use module scope.
	for _, local := range scope.locals {
		if local.Expr.Range().Overlaps(expr.Range()) {
			return false
		}
	}

	return true
}

func (scope evaluationScope) evaluate(expr hcl.Expression) (cty.Value, bool) {
	if scope.deferred(expr) {
		if scope.requireValueEvidence {
			return deferredInput(expr)
		}

		// The provider shape reader can still compare alternatives to an
		// unknown selector without using its sampled value.
		return cty.DynamicVal, true
	}

	if !scope.dependsOnIterator(expr) {
		if value, ok := scope.module(expr); ok {
			return value, true
		}

		scope.iterators = nil
	}

	ctx := scope.evaluationContext(expr)
	if ctx == nil {
		return cty.NilVal, false
	}

	if len(scope.iterators) != 0 {
		ctx.Functions = iteratorFunctions
	}

	value, diags := expr.Value(ctx)

	return value, !diags.HasErrors()
}

func (scope evaluationScope) evaluationContext(expr hcl.Expression) *hcl.EvalContext {
	refs := expr.Variables()

	// Resolve module references separately so that a local used alongside
	// an iterator still sees the module's original lexical scope.
	variables := make(map[string]cty.Value, len(refs))
	members := map[string]map[string]cty.Value{}

	for _, ref := range refs {
		name := ref.RootName()
		if bound, found := scope.iterators[name]; found {
			variables[name] = bound

			continue
		}

		var (
			attr   hcl.TraverseAttr
			member bool
		)
		if len(ref) > 1 {
			attr, member = ref[1].(hcl.TraverseAttr)
		}

		if !member {
			// An outer comprehension iterator can be a value in its own right.
			root := ref[:1]

			value, ok := scope.module(&hclsyntax.ScopeTraversalExpr{Traversal: root, SrcRange: root.SourceRange()})
			if !ok {
				return nil
			}

			variables[name] = value

			continue
		}

		if members[name] == nil {
			members[name] = map[string]cty.Value{}
		}

		value, ok := scope.moduleMember(ref[:2], attr.Name)
		if !ok {
			return nil
		}

		members[name][attr.Name] = value
	}

	for name, attrs := range members {
		if _, whole := variables[name]; !whole {
			variables[name] = cty.ObjectVal(attrs)
		}
	}

	return &hcl.EvalContext{Variables: variables}
}

func (scope evaluationScope) moduleMember(ref hcl.Traversal, attr string) (cty.Value, bool) {
	if ref.RootName() == "local" {
		if local := scope.locals[attr]; local != nil {
			return scope.module(local.Expr)
		}
	}

	span := ref.SourceRange()
	if ref.RootName() == "var" && strings.HasSuffix(span.Filename, ".json") {
		// A decoded template's byte range cannot be reparsed by the SDK.
		// A free reference in a native module local has the same variable binding.
		if scope.nativeVariables != nil {
			if source := scope.nativeVariables()[attr]; source != nil {
				return scope.module(&hclsyntax.ScopeTraversalExpr{Traversal: source, SrcRange: source.SourceRange()})
			}
		}

		if input, declared := scope.variables[attr]; declared {
			return cty.DynamicVal.WithMarks(input.Marks()), true
		}
	}

	return scope.module(&hclsyntax.ScopeTraversalExpr{Traversal: ref, SrcRange: span})
}

func (resource repetition) instances(scope evaluationScope, reader expressionReader) iter.Seq[evaluationScope] {
	resource = resource.effective()

	return func(yield func(evaluationScope) bool) {
		limit := math.MaxInt
		if !scope.hasInputValidation {
			limit = resource.instanceLimit(reader)
		}

		if limit == 0 {
			return
		}

		switch {
		case resource.count != nil && resource.forEach != nil:
			return
		case resource.count != nil:
			value, ok := scope.evaluate(resource.count)
			if !ok || value.IsNull() || value.HasMark(marks.Ephemeral) || reader.protectedLookup(resource.count) {
				return
			}

			// A direct sensitive count still has public Terraform instance indexes.
			count, _ := value.Unmark()

			total, _ := minimumCount(count)
			for i := range min(total, limit) {
				if !yield(scope.withIterator("count", cty.ObjectVal(map[string]cty.Value{"index": cty.NumberIntVal(int64(i))}))) {
					return
				}
			}
		case resource.forEach != nil:
			scope.forEachInstances(resource.forEach, reader)(yield)
		default:
			yield(scope)
		}
	}
}

// Use concrete public bindings to limit the prefix of count indexes checked.
// For for_each only an empty expansion proves absence without comparing keys.
func (resource repetition) instanceLimit(reader expressionReader) int {
	expr := resource.forEach
	if resource.count != nil {
		expr = resource.count
	}

	if expr == nil || len(reader.variables) == 0 {
		return math.MaxInt
	}

	reader.checkingHost = true
	if !reader.unresolvedInputs(expr, map[string]bool{}) {
		return math.MaxInt
	}

	// Evaluate the collection itself so a length call can contribute its size.
	byLength := false

	if resource.count != nil {
		if call, ok := reader.resolveAlias(expr).expr.(*hclsyntax.FunctionCallExpr); ok &&
			strings.TrimPrefix(call.Name, "core::") == "length" && !call.ExpandFinal && len(call.Args) == 1 {
			expr = call.Args[0]
			byLength = true
		}
	}

	trial := booleanProjection{requireReadableInput: true}

	outcomes, supported := trial.outcomes(reader, expr)
	if !supported {
		return math.MaxInt
	}

	limit := math.MaxInt
	for _, value := range outcomes.values {
		limit = min(limit, resource.instanceLimitForValue(value, byLength))
	}

	return limit
}

// Invalid repetition values cannot witness an instance count. Return MaxInt
// when the value does not establish a tighter limit.
func (resource repetition) instanceLimitForValue(value cty.Value, byLength bool) int {
	if value.IsNull() {
		return math.MaxInt
	}

	if resource.count != nil && !byLength {
		if n, valid := minimumCount(value); valid {
			return n
		}

		return math.MaxInt
	}

	typ := value.Type()
	if byLength && typ == cty.String {
		// ASCII grapheme boundaries are stable, including CRLF. For other
		// strings only nonemptiness is independent of the Unicode tables.
		s := value.AsString()
		if strings.IndexFunc(s, func(r rune) bool { return r > unicode.MaxASCII }) >= 0 {
			return 1
		}

		return len(s) - strings.Count(s, "\r\n")
	}

	if byLength && knownCollection(value) || typ.IsMapType() || typ.IsObjectType() || typ.Equals(cty.Set(cty.String)) {
		return value.LengthInt()
	}

	return math.MaxInt
}

func (scope evaluationScope) forEachInstances(expr hcl.Expression, reader expressionReader) iter.Seq[evaluationScope] {
	return func(yield func(evaluationScope) bool) {
		protected := reader.protectedLookup(expr)
		if scope.deferred(expr) {
			reader.publicInstances(scope, "each", expr, protected)(yield)

			return
		}

		value, ok := scope.evaluate(expr)
		if !ok || value.IsNull() || value.IsMarked() {
			return
		}

		typ := value.Type()
		if !typ.IsMapType() && !typ.IsObjectType() && !typ.Equals(cty.Set(cty.String)) {
			return
		}

		if protected {
			reader.publicInstances(scope, "each", expr, true)(yield)

			return
		}

		scope.collection("each", value)(yield)
	}
}

// An unresolved selector may choose different maps containing a common key, or
// different nonempty maps with no common key at all. Only those public facts
// can establish an iteration; the host's selected keys, values and ordinal
// must not refine it.
func (reader expressionReader) publicInstances(scope evaluationScope, name string, expr hcl.Expression, protected bool) iter.Seq[evaluationScope] {
	return func(yield func(evaluationScope) bool) {
		scope.unbound = true

		unknown := cty.DynamicVal
		if protected {
			unknown = unknown.Mark(marks.Sensitive)
		}

		visit := func(key cty.Value, source sourceExpr) bool {
			value := source.iterationValue(reader, unknown)

			return yield(scope.withIterator(name, cty.ObjectVal(map[string]cty.Value{"key": key, "value": value})))
		}

		collection := reader.inspect(expr)
		for member := range collection.members {
			if member.literal && !visit(cty.StringVal(member.name), member.value) {
				return
			}
		}

		for i, element := range collection.indexedElements {
			key := unknown
			if !collection.unordered {
				key = cty.NumberIntVal(int64(i))
			}

			if !visit(key, element) {
				return
			}
		}

		if len(collection.present) == 0 && len(collection.elements) == 0 && collection.hasElement() {
			visit(unknown, sourceExpr{})
		}
	}
}

// A protected selection can hide one field while public siblings still have
// an independently authored shape. Without that evidence, keep its mark.
func (source sourceExpr) iterationValue(reader expressionReader, unknown cty.Value) cty.Value {
	if source.expr == nil {
		return unknown
	}

	reader = source.reader(reader)
	if !unknown.IsMarked() {
		return reader.alternativeValue(source.expr)
	}

	if partial := reader.reconstructAlternative(source.expr).value(); partial.IsKnown() {
		return partial
	}

	return unknown
}

// count must eventually be a whole, nonnegative number. A refined unknown
// count may guarantee an initial range of instance indexes.
func minimumCount(value cty.Value) (int, bool) {
	count, err := convert.Convert(value, cty.Number)
	if err != nil {
		return 0, false
	}

	if !count.IsKnown() {
		bound, inclusive := count.Range().NumberLowerBound()
		if !count.Range().DefinitelyNotNull() || !bound.IsKnown() || bound.RawEquals(cty.NegativeInfinity) {
			return 0, false
		}

		count, err = stdlib.Ceil(bound)
		if err != nil {
			return 0, false
		}

		if !inclusive && count.RawEquals(bound) {
			count = count.Add(cty.NumberIntVal(1))
		}
	}

	var total int

	err = gocty.FromCtyValue(count, &total)
	if err != nil || total < 0 {
		return 0, false
	}

	return total, true
}

func (scope evaluationScope) collection(name string, collection cty.Value) iter.Seq[evaluationScope] {
	return func(yield func(evaluationScope) bool) {
		values, protected := collection.Unmark()
		for key, value := range knownElements(values) {
			iterator := cty.ObjectVal(map[string]cty.Value{
				"key": key.WithMarks(protected), "value": value.WithMarks(protected),
			})
			if !yield(scope.withIterator(name, iterator)) {
				return
			}
		}
	}
}

// An unknown collection can still have a known shape or a positive minimum
// length. Only visit elements whose existence follows from that evidence.
func knownElements(values cty.Value) iter.Seq2[cty.Value, cty.Value] {
	return func(yield func(cty.Value, cty.Value) bool) {
		typ := values.Type()
		if values.IsNull() || !typ.IsCollectionType() && !typ.IsTupleType() && !typ.IsObjectType() {
			return
		}

		if values.IsKnown() {
			values.Elements()(yield)

			return
		}

		if !values.Range().DefinitelyNotNull() {
			return
		}

		switch {
		case typ.IsObjectType():
			for key, element := range typ.AttributeTypes() {
				if !yield(cty.StringVal(key), cty.UnknownVal(element)) {
					return
				}
			}
		case typ.IsTupleType():
			for i, element := range typ.TupleElementTypes() {
				if !yield(cty.NumberIntVal(int64(i)), cty.UnknownVal(element)) {
					return
				}
			}
		case values.Range().LengthLowerBound() > 0:
			key := cty.UnknownVal(cty.String)
			if typ.IsListType() {
				key = cty.Zero
			} else if typ.IsSetType() {
				key = cty.UnknownVal(typ.ElementType())
			}

			yield(key, cty.UnknownVal(typ.ElementType()))
		}
	}
}
