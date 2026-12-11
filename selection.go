package main

import (
	"maps"
	"math/big"
	"slices"
	"strconv"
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
		if result, public := reader.publicSelectorInvariant(expr); public {
			return result, true
		}

		return cty.DynamicVal.Mark(marks.Sensitive), true
	}

	if reader.template != nil && reader.template.span.Overlaps(expr.Range()) && (!ok || !value.IsKnown()) {
		reader.template.unknownSelector = true

		if !ok {
			return cty.DynamicVal, true
		}
	}

	// A public position or predicate can be fixed even while the host's
	// collection is unknown. Choosing it also requires the operand to succeed.
	if !ok || !value.IsKnown() && !value.IsMarked() {
		derived := reader.alternative(expr)
		if v := derived.value(); derived.guaranteed && v.IsKnown() && !v.IsMarked() {
			return v, true
		}
	}

	return value, ok
}

// Public operands can establish a scalar even when the host used a
// provisional collection order or element type. A protected selection or
// caught failure still requires an opaque selector.
func (reader expressionReader) publicSelectorInvariant(expr hcl.Expression) (cty.Value, bool) {
	marked, missing := reader.inputProtection(expr)
	if marked || missing || reader.protectedLocalLookup(expr, map[string]bool{}, false) {
		return cty.NilVal, false
	}

	result := reader.reconstructAlternative(expr)
	value := result.value()

	return value, result.guaranteed && value.Type().IsPrimitiveType() && value.IsKnown() && !value.IsNull() && !value.IsMarked()
}

// try returns the first successful argument. A protected input can change
// which arguments fail, so only public evidence can exclude an alternative.
func (reader expressionReader) tryResults(call *hclsyntax.FunctionCallExpr) (alternativeResults, int) {
	var results alternativeResults

	for i, arg := range call.Args {
		if reader.evaluationEvidence(arg) == evaluationError {
			continue
		}

		arm := reader.alternative(arg)
		if arm.guaranteed && len(results.values) == 0 {
			return arm, i
		}

		results.values = append(results.values, arm.values...)

		if arm.guaranteed {
			results.guaranteed = true

			break
		}
	}

	return results, -1
}

// values contains the public evidence for each possible result. guaranteed
// means public evidence establishes that evaluation produces a value.
type alternativeResults struct {
	values     []cty.Value
	guaranteed bool
	sequence   orderedRows
	stringSet  *stringMembership
	// Values in key order when the exact set of object keys is unknown.
	objectRows orderedRows
	// Only children that a single cty value cannot represent need this table.
	// Object constructors use attribute names and tuples use decimal indexes.
	children map[string]alternativeResults
}

func singleResult(value cty.Value, guaranteed bool) alternativeResults {
	return alternativeResults{values: []cty.Value{value}, guaranteed: guaranteed}
}

// The single cty value omits alternatives, child positions, or evidence
// about whether selecting a child can fail.
func (results alternativeResults) hasChoices() bool {
	return len(results.values) > 1 || results.sequence != nil || results.objectRows != nil || len(results.children) > 0 || results.stringSet != nil
}

// A folded scalar remains usable when every successful alternative agrees.
func (results alternativeResults) refinesFoldedValue(folded cty.Value) bool {
	if len(results.values) > 1 {
		return slices.ContainsFunc(results.values, func(value cty.Value) bool { return !value.RawEquals(folded) })
	}

	return results.hasChoices()
}

// A containing expression can use one value directly. Keep multiple possible
// results opaque when the containing operation cannot be applied to each one.
func (results alternativeResults) value() cty.Value {
	if len(results.values) == 1 {
		return results.values[0]
	}

	return cty.DynamicVal
}

func (reader expressionReader) fallbackShape(call *hclsyntax.FunctionCallExpr) shape {
	var results alternativeResults

	only := -1

	lazy := strings.TrimPrefix(call.Name, "core::") == "try"
	if lazy {
		results, only = reader.tryResults(call)
	} else {
		results = reader.functionAlternatives(call)
	}

	// A declaration receives the selected value on every successful
	// evaluation. An unused eager operand can still make a caught call fail.
	if !results.guaranteed && (reader.explicit || lazy) {
		return shape{restricted: true}
	}

	span := call.Range()

	if only >= 0 && results.sequence != nil {
		source := reader.inspect(call.Args[only])
		source.use = &span
		source.restricted = true

		return source
	}

	result := results.shape(reader, span)
	result.restricted = true

	return result
}

// A synthetic child has the enclosing use's range. Delay the inspection of its
// own children until a target type asks for them.
type recoveredChild struct {
	hcl.Expression

	results alternativeResults
}

func (results alternativeResults) source(span hcl.Range) sourceExpr {
	expr := hcl.StaticExpr(results.value(), span)
	if results.hasChoices() {
		return sourceExpr{expr: &recoveredChild{expr, results}}
	}

	return sourceExpr{expr: evaluatedExpr{expr}}
}

func (results alternativeResults) shape(reader expressionReader, span hcl.Range) shape {
	if results.objectRows != nil {
		return results.memberShape(span)
	}

	if rows := results.sequenceRows(); rows != nil {
		result := rows.shape(span)
		results.addCommonRows(reader, &result, span)

		return result
	}

	if len(results.children) > 0 && results.value().Type().IsObjectType() {
		result := collectionShape(results.value(), span, func(key, _ cty.Value) sourceExpr {
			return results.traverse(hcl.Traversal{hcl.TraverseIndex{Key: key}}).source(span)
		})
		result.restricted = true

		return result
	}

	if len(results.values) == 1 {
		return shapeFromValue(results.values[0], span)
	}

	choices := make([]sourceExpr, 0, len(results.values))
	for _, value := range results.values {
		choices = append(choices, sourceExpr{expr: evaluatedExpr{hcl.StaticExpr(value, span)}})
	}

	result := reader.commonShape(choices, span)
	// A folded host binding can describe just one of several successful results.
	result.restricted = true

	return result
}

func (reader expressionReader) alternativeValue(expr hcl.Expression) cty.Value {
	return reader.alternative(expr).value()
}

func (reader expressionReader) alternative(expr hcl.Expression) alternativeResults {
	marked, unavailable := reader.inputProtection(expr)
	if marked || unavailable || reader.protectedLookup(expr) {
		return reader.reconstructAlternative(expr)
	}

	value, ok := reader.value(expr)
	if !ok || value.Type() == cty.DynamicPseudoType && !value.IsKnown() {
		return reader.reconstructAlternative(expr)
	}

	if value.IsWhollyKnown() {
		// HCL can fold equal arms or a fixed index before an input is
		// bound. Its value on success does not prove evaluation succeeds.
		if reader.unresolvedInputs(expr, map[string]bool{}) {
			reconstructed := reader.reconstructAlternative(expr)
			if reconstructed.refinesFoldedValue(value) {
				return reconstructed
			}

			return singleResult(value, reconstructed.guaranteed)
		}

		return singleResult(value, true)
	}
	// A partially known value alone cannot prove that every eager operand
	// succeeds. Even one recoverable value can still depend on a guard that
	// may fail. Preserve that value together with its success guarantee.
	result := reader.reconstructAlternative(expr)
	if len(result.values) == 0 || result.guaranteed || result.value().IsKnown() || result.hasChoices() {
		return result
	}

	return singleResult(value, false)
}

func (reader expressionReader) unresolvedInputs(expr hcl.Expression, seen map[string]bool) bool {
	for _, ref := range expr.Variables() {
		if definition := reader.unvisitedLocal(ref, seen); definition != nil && reader.inModule().unresolvedInputs(definition.Expr, seen) {
			return true
		}

		source := &hclsyntax.ScopeTraversalExpr{Traversal: ref, SrcRange: ref.SourceRange()}
		if value, ok := reader.value(source); !ok || !value.IsWhollyKnown() {
			return true
		}
	}

	return false
}

func (reader expressionReader) reconstructAlternative(expr hcl.Expression) alternativeResults {
	if hcljson.IsJSONExpression(expr) {
		if template, ok := reader.decodedTemplate(expr.Range()); ok && template != nil {
			expr = template
		}
	}

	expr = unwrapValue(expr)
	if member, nonNull := reader.singletonMember(expr); member.expr != nil {
		scope := member.reader(reader)
		if scope.active[member.expr] {
			return singleResult(cty.DynamicVal, false)
		}

		if scope.active == nil {
			scope.active = map[hcl.Expression]bool{}
		}

		scope.active[member.expr] = true
		defer delete(scope.active, member.expr)

		result := scope.alternative(member.expr)
		result.guaranteed = result.guaranteed && nonNull

		return result
	}

	switch part := expr.(type) {
	case *hclsyntax.BinaryOpExpr:
		return reader.operatorResult(part.Op, part.LHS, part.RHS)
	case *hclsyntax.UnaryOpExpr:
		return reader.operatorResult(part.Op, part.Val)
	case *hclsyntax.ScopeTraversalExpr:
		return reader.referenceAlternatives(part)
	case *hclsyntax.RelativeTraversalExpr:
		return reader.alternative(part.Source).traverse(part.Traversal)
	case *hclsyntax.IndexExpr:
		return reader.indexAlternatives(part)
	case *hclsyntax.ForExpr:
		return reader.forAlternatives(part)
	case *hclsyntax.SplatExpr:
		return reader.splatAlternatives(part)
	case *hclsyntax.ConditionalExpr:
		return reader.conditionalAlternatives(part)
	}

	pairs, diags := hcl.ExprMap(expr)
	if !diags.HasErrors() {
		return reader.objectAlternatives(expr, pairs)
	}

	list, diags := hcl.ExprList(expr)
	if !diags.HasErrors() {
		return reader.tupleAlternatives(list)
	}

	if call, ok := expr.(*hclsyntax.FunctionCallExpr); ok {
		if value, deferred := deferredInput(call); deferred {
			return singleResult(value, true)
		}

		return reader.functionAlternatives(call)
	}

	return singleResult(cty.DynamicVal, false)
}

func (reader expressionReader) tupleAlternatives(list []hcl.Expression) alternativeResults {
	elements := make([]cty.Value, len(list))
	result := alternativeResults{guaranteed: true}

	for i, elem := range list {
		child := reader.alternative(elem)
		if len(child.values) == 0 {
			return child
		}

		elements[i] = recordConstructorChild(&result, strconv.Itoa(i), child)
	}

	result.values = []cty.Value{cty.TupleVal(elements)}

	return result
}

func (reader expressionReader) objectAlternatives(expr hcl.Expression, pairs []hcl.KeyValuePair) alternativeResults {
	members := make(map[string]cty.Value, len(pairs))
	result := alternativeResults{guaranteed: true}

	for _, pair := range pairs {
		name, ok := reader.objectKey(pair.Key)
		if !ok && len(pairs) == 1 {
			return reader.singletonObject(expr)
		}

		if !ok {
			return singleResult(cty.DynamicVal, false)
		}

		child := reader.alternative(pair.Value)
		if len(child.values) == 0 {
			return child
		}

		members[name] = recordConstructorChild(&result, name, child)
	}

	result.values = []cty.Value{cty.ObjectVal(members)}

	return result
}

func recordConstructorChild(results *alternativeResults, key string, child alternativeResults) cty.Value {
	results.guaranteed = results.guaranteed && child.guaranteed

	// A concrete child value alone cannot represent failure of its operand.
	if child.hasChoices() || !child.guaranteed && child.value().IsKnown() {
		if results.children == nil {
			results.children = map[string]alternativeResults{}
		}

		results.children[key] = child
	} else {
		// A later object key wins even when its value needs no extra evidence.
		delete(results.children, key)
	}

	return child.value()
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

	return key.selectEach(func(index cty.Value) alternativeResults {
		return collection.traverse(hcl.Traversal{hcl.TraverseIndex{Key: index, SrcRange: expr.BracketRange}})
	})
}

// Replay only public selector alternatives. A missing index excludes that
// success and keeps a try fallback reachable; marks never choose a selector.
func (results alternativeResults) selectEach(selectKey func(cty.Value) alternativeResults) alternativeResults {
	result := alternativeResults{guaranteed: results.guaranteed}
	for _, index := range results.values {
		if !index.IsKnown() || index.ContainsMarked() {
			return singleResult(cty.DynamicVal, false)
		}

		child := selectKey(index)
		if len(results.values) == 1 {
			child.guaranteed = child.guaranteed && results.guaranteed

			return child
		}

		result.guaranteed = result.guaranteed && child.guaranteed
		result.values = append(result.values, child.values...)
	}

	return result
}

func (reader expressionReader) functionAlternatives(call *hclsyntax.FunctionCallExpr) alternativeResults {
	name := strings.TrimPrefix(call.Name, "core::")
	switch name {
	case "merge":
		return reader.collectionCall(call, stdlib.MergeFunc)
	case "jsonencode":
		return reader.replayFunction(call, stdlib.JSONEncodeFunc)
	case "reverse":
		return reader.reverseAlternatives(call)
	case "toset", "setsubtract", "setintersection", "setunion":
		return reader.stringSetCall(call)
	}

	if call.ExpandFinal {
		if op, ok := iteratorFunctions[call.Name]; ok {
			return reader.replayFunction(call, op)
		}

		return singleResult(cty.DynamicVal, false)
	}

	return reader.fixedCall(call, name)
}

func (reader expressionReader) fixedCall(call *hclsyntax.FunctionCallExpr, name string) alternativeResults {
	const binaryArity = 2

	switch name {
	case "substr":
		return reader.substringResult(call.Args)
	case "length", "tostring", "tonumber", "tobool", "flatten", "values", "one":
		if len(call.Args) == 1 {
			return reader.alternative(call.Args[0]).unaryCall(name)
		}
	case "convert":
		if len(call.Args) == binaryArity {
			return reader.conversionResult(call)
		}
	case "anytrue", "alltrue":
		return reader.booleanReduction(call, name == "anytrue")
	case "contains":
		if len(call.Args) == binaryArity {
			return reader.containsResult(call.Args[0], call.Args[1])
		}
	case "tolist", "sort":
		return reader.stringSetList(call)
	case "lookup":
		return reader.lookupAlternatives(call.Args)
	case "coalescelist":
		return reader.coalesceLists(call.Args)
	case "concat":
		return reader.concatAlternatives(call.Args)
	case "try":
		results, _ := reader.tryResults(call)

		return results
	case "sensitive":
		if len(call.Args) == 1 {
			return reader.sensitiveAlternative(call.Args[0])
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

	if operation, ok := iteratorFunctions[call.Name]; ok {
		return reader.replayFunction(call, operation)
	}

	return singleResult(cty.DynamicVal, false)
}

func (reader expressionReader) reverseAlternatives(call *hclsyntax.FunctionCallExpr) alternativeResults {
	return reader.withCollectionOperands(call, func(args []alternativeResults, guaranteed bool) alternativeResults {
		if len(args) != 1 {
			return singleResult(cty.DynamicVal, false)
		}

		return args[0].reversed(guaranteed)
	})
}

func (results alternativeResults) reversed(guaranteed bool) alternativeResults {
	if len(results.values) == 1 {
		if members := results.stringSet; members != nil && results.value().Type().IsSetType() {
			result := members.result(cty.List(cty.String), guaranteed)
			result.sequence = members.rows(false)

			return result
		}

		if value, ok := results.exactSequenceValue(); ok {
			return applyCollection(stdlib.ReverseListFunc, []cty.Value{value}, guaranteed)
		}

		if rows := results.sequenceRows(); rows != nil {
			result := singleResult(cty.DynamicVal, guaranteed)
			result.sequence = slices.Clone(rows)
			slices.Reverse(result.sequence)

			return result
		}
	}

	if slices.ContainsFunc(results.values, partialSet) {
		if result, ok := unorderedSetSequence(results.values, guaranteed); ok {
			return result
		}
	}

	// Unequal lengths can align a common suffix only after reversal. A
	// partially known set can still reorder or deduplicate its members.
	result := alternativeResults{guaranteed: guaranteed}

	for _, value := range results.values {
		if partialSet(value) {
			unknown := cty.UnknownVal(cty.List(value.Type().ElementType())).WithSameMarks(value)
			result.guaranteed = result.guaranteed && value.Range().DefinitelyNotNull()
			result.values = append(result.values, unknown)

			continue
		}

		reversed := applyCollection(stdlib.ReverseListFunc, []cty.Value{value}, true)
		result.guaranteed = result.guaranteed && reversed.guaranteed
		result.values = append(result.values, reversed.values...)
	}

	return result
}

// A lookup can return a public value even when evaluating the collection or
// its unused default could fail. Preserve those operands' success guarantees
// and verify every possible map default against the element type.
func (reader expressionReader) lookupAlternatives(args []hclsyntax.Expression) alternativeResults {
	uncertain := singleResult(cty.DynamicVal, false)
	if len(args) < 2 || len(args) > lookupWithDefault {
		return uncertain
	}

	source := reader.alternative(args[0])
	key := reader.alternative(args[1])
	table := source.value()

	if !knownCollection(table) {
		return uncertain
	}

	guaranteed := source.guaranteed

	var fallback []cty.Value

	if len(args) == lookupWithDefault {
		input := reader.alternative(args[2])
		if len(input.values) == 0 {
			return input
		}

		guaranteed = guaranteed && input.guaranteed
		if table.Type().IsMapType() {
			guaranteed = guaranteed && (typeConstraint{typ: table.Type().ElementType()}).acceptsResults(input)
		}

		fallback = []cty.Value{input.value()}
	}

	return key.selectEach(func(selector cty.Value) alternativeResults {
		index, err := convert.Convert(selector, cty.String)
		if err != nil || index.IsNull() {
			return uncertain
		}

		operands := append([]cty.Value{table, index}, fallback...)

		value, err := iteratorFunctions["lookup"].Call(operands)
		if err != nil || value.Type() == cty.DynamicPseudoType {
			return uncertain
		}

		return singleResult(value, guaranteed)
	})
}

func (reader expressionReader) collectionCall(call *hclsyntax.FunctionCallExpr, operation function.Function) alternativeResults {
	return reader.withCollectionOperands(call, func(args []alternativeResults, guaranteed bool) alternativeResults {
		values := make([]cty.Value, len(args))
		for i, arg := range args {
			values[i] = arg.value()
		}

		return applyCollection(operation, values, guaranteed)
	})
}

// Terraform evaluates every operand, including the final tuple/list/set
// supplied through argument expansion, before invoking the function.
func (reader expressionReader) withCollectionOperands(call *hclsyntax.FunctionCallExpr, apply func([]alternativeResults, bool) alternativeResults) alternativeResults {
	args := make([]alternativeResults, 0, len(call.Args))
	guaranteed := true

	for i, expr := range call.Args {
		arg := reader.alternative(expr)
		if len(arg.values) == 0 {
			return arg
		}

		guaranteed = guaranteed && arg.guaranteed
		if call.ExpandFinal && i == len(call.Args)-1 {
			expanded, ok := arg.expandedOperands()
			if !ok {
				return singleResult(cty.DynamicVal, false)
			}

			args = append(args, expanded...)
		} else {
			args = append(args, arg)
		}
	}

	return apply(args, guaranteed)
}

// Expanding a fixed tuple or list passes each element in order, retaining
// evidence associated with constructor children. A set needs concrete order.
func (results alternativeResults) expandedOperands() ([]alternativeResults, bool) {
	if results.sequence != nil {
		args := make([]alternativeResults, 0, len(results.sequence))
		for _, row := range results.sequence {
			if !row.required || row.unordered {
				return nil, false
			}

			args = append(args, row.body)
		}

		return args, true
	}

	value := results.value()
	typ := value.Type()

	ordered := typ.IsListType() || typ.IsTupleType() || typ.IsSetType() && value.IsWhollyKnown()
	if !knownCollection(value) || !ordered {
		return nil, false
	}

	operands := make([]alternativeResults, 0, value.LengthInt())
	for key, v := range value.Elements() {
		child := singleResult(v, results.guaranteed)
		if selected, ok := results.selectedChild(hcl.TraverseIndex{Key: key}); ok {
			child = selected
		}

		operands = append(operands, child)
	}

	return operands, true
}

func applyCollection(operation function.Function, args []cty.Value, guaranteed bool) alternativeResults {
	for _, arg := range args {
		guaranteed = guaranteed && arg.IsKnown() && !arg.IsMarked()
	}

	value, err := operation.Call(args)
	if err != nil {
		return singleResult(cty.DynamicVal, false)
	}

	return singleResult(value, guaranteed)
}

func (reader expressionReader) variableDeclaration(ref hcl.Traversal) cty.Value {
	if len(ref) >= 2 && ref.RootName() == "var" {
		if attr, ok := ref[1].(hcl.TraverseAttr); ok {
			return reader.variables[attr.Name]
		}
	}

	return cty.NilVal
}

// Carry the declaration's public type and non-nullness across sensitive(var.x).
// The concrete payload, including its nullness, stays private.
func (reader expressionReader) sensitiveAlternative(expr hcl.Expression) alternativeResults {
	arg := reader.alternative(expr)
	if len(arg.values) == 0 {
		return arg
	}

	input := arg.value()

	ref, diags := hcl.AbsTraversalForExpr(expr)
	if !diags.HasErrors() && len(ref) == 2 {
		if declared := reader.variableDeclaration(ref); declared != cty.NilVal {
			input = declared
			arg.guaranteed = true
		}
	}

	return singleResult(opaqueValue(input).Mark(marks.Sensitive), arg.guaranteed)
}

// Only an abstract refinement can establish non-nullness here. A known marked
// value, including a marked null, carries no public evidence about its payload.
func opaqueValue(input cty.Value) cty.Value {
	unmarked, _ := input.Unmark()

	opaque := cty.UnknownVal(input.Type())
	if !unmarked.IsKnown() && unmarked.Range().DefinitelyNotNull() {
		return opaque.RefineNotNull()
	}

	return opaque
}

const bindingSteps = 2 // Terraform namespace and name.

func (reader expressionReader) referenceAlternatives(expr *hclsyntax.ScopeTraversalExpr) alternativeResults {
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
		if declared {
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

	scope := reader.inModule()
	if !reader.checkingHost && reader.module != nil {
		cache := reader.module.foldedLocals
		if local := cache[name.Name]; local.folded {
			if local.results == nil {
				results := scope.alternative(definition)
				local.results = &results
				cache[name.Name] = local
			}

			return local.results.traverse(ref[bindingSteps:])
		}
	}

	return scope.alternative(definition).traverse(ref[bindingSteps:])
}

// A step may succeed, always fail, or depend on an unknown or protected
// container. Only a proven failure removes a possible result.
func (results alternativeResults) traverse(steps hcl.Traversal) alternativeResults {
	if len(steps) == 0 {
		return results
	}

	if child, found := results.selectedChild(steps[0]); found {
		// Terraform evaluates the whole operand before selecting its child.
		child.guaranteed = child.guaranteed && results.guaranteed

		return child.traverse(steps[1:])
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

func (results alternativeResults) selectedChild(step hcl.Traverser) (alternativeResults, bool) {
	if index, ok := step.(hcl.TraverseIndex); ok && results.sequence != nil {
		if i, public := sequenceIndex(index.Key); public {
			return results.sequence.at(i)
		}

		return alternativeResults{}, false
	}

	if results.objectRows != nil {
		if key, ok := constructorKey(cty.EmptyObject, step); ok {
			child, found := results.children[key]

			return child, found
		}
	}

	if len(results.children) > 0 {
		if key, ok := constructorKey(results.value().Type(), step); ok {
			child, found := results.children[key]

			return child, found
		}
	}

	return alternativeResults{}, false
}

func constructorKey(typ cty.Type, step hcl.Traverser) (string, bool) {
	switch key := step.(type) {
	case hcl.TraverseAttr:
		return cty.NormalizeString(key.Name), typ.IsObjectType()
	case hcl.TraverseIndex:
		if typ.IsTupleType() {
			index, ok := sequenceIndex(key.Key)

			return strconv.FormatInt(index, 10), ok
		}

		value, err := convert.Convert(key.Key, cty.String)
		if err != nil || !value.IsKnown() || value.IsNull() || value.IsMarked() {
			return "", false
		}

		return value.AsString(), true
	}

	return "", false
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

	return reader.read(source.indexedElement(key))
}

func (source shape) indexedElement(key cty.Value) sourceExpr {
	index, ok := sequenceIndex(key)
	if !ok || source.unordered || index >= int64(len(source.elements)) {
		return sourceExpr{}
	}

	return source.child(source.elements[index])
}

func sequenceIndex(key cty.Value) (int64, bool) {
	if key == cty.NilVal || key.IsMarked() || key.IsNull() || !key.IsKnown() {
		return 0, false
	}

	number, err := convert.Convert(key, cty.Number)
	if err != nil {
		return 0, false
	}

	index, accuracy := number.AsBigFloat().Int64()

	return index, accuracy == big.Exact && index >= 0
}

// A predicate's value on success and proof that it will succeed are separate.
// A nullable or fallible predicate can still constrain the successful rows.
// A protected Boolean contributes only its public type and nullability.
func (results alternativeResults) guard() (cty.Value, bool) {
	condition, safe := results.operand(cty.Bool)
	if condition == cty.NilVal || condition.IsNull() {
		return cty.NilVal, false
	}

	return condition, results.guaranteed && safe && condition.Range().DefinitelyNotNull()
}

// HCL unifies the result types before selecting a branch. An opaque arm
// cannot establish what coercion HCL would apply to its sibling.
func (reader expressionReader) conditionalAlternatives(expr *hclsyntax.ConditionalExpr) alternativeResults {
	condition, guaranteed := reader.alternative(expr.Condition).guard()
	if condition == cty.NilVal {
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

	results := alternativeResults{guaranteed: guaranteed}

	for _, branch := range []bool{true, false} {
		if condition.IsKnown() && condition.True() != branch {
			continue
		}

		value, diags := conditionalValue(cty.BoolVal(branch), left.value(), right.value())
		if diags.HasErrors() {
			return singleResult(cty.DynamicVal, false)
		}

		selected := left
		if !branch {
			selected = right
		}

		sourceType := selected.value().Type()
		certain := value.IsWhollyKnown() || sourceType.Equals(value.Type()) || convert.GetConversion(sourceType, value.Type()) != nil
		results.guaranteed = results.guaranteed && certain
		results.values = append(results.values, value)
	}

	return results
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
	if !ok || condition == cty.NilVal {
		return shape{}
	}

	// Neither the value nor the nullness of a protected guard identifies an
	// arm. Both can supply evidence at a mandatory conversion boundary.
	if condition.IsMarked() {
		condition = cty.UnknownVal(cty.Bool).Mark(marks.Sensitive)
	}

	if condition.IsNull() {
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
		result := reader.read(choices[0])
		// A public invariant can select an arm even when the host folded
		// the enclosing conditional to the other arm.
		result.restricted = result.restricted || reader.protectedLookup(expr.Condition)

		return result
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
