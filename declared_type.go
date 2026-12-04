package main

import (
	"fmt"
	"strconv"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/ext/typeexpr"
	hcljson "github.com/hashicorp/hcl/v2/json"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
)

type declaredTypeRule struct{ tflint.DefaultRule }

func (*declaredTypeRule) Name() string              { return "provider_schema_discarded_typed_object_attribute" }
func (*declaredTypeRule) Enabled() bool             { return false }
func (*declaredTypeRule) Severity() tflint.Severity { return tflint.WARNING }
func (*declaredTypeRule) Link() string {
	return "https://github.com/cysp/tflint-ruleset-provider-schema#terraform-type-conversions"
}

func (r *declaredTypeRule) Check(runner tflint.Runner) error {
	mod, root, err := readRootModule(runner)
	if err != nil || len(mod.files) == 0 {
		return err
	}

	var config struct {
		VarFiles []string `hclext:"var_files,optional"`
	}

	err = runner.DecodeRuleConfig(r.Name(), &config)
	if err != nil {
		return fmt.Errorf("reading %s configuration: %w", r.Name(), err)
	}

	groups, err := moduleBlockGroups(mod.files)
	if err != nil {
		return err
	}

	decls := declarations(groups)
	scope := moduleScope(runner, mod)
	scope.requireValueEvidence = true
	reader := scope.reader()
	issues := discardedAttributes{}

	constants := constantReader(mod.files)
	for _, decl := range decls.variables {
		decl.checkDefault(constants, issues.report)
	}

	for _, output := range decls.outputs {
		target := constraintOf(output["type"])
		target.checkDefaults(constants, issues.report)

		if value := output["value"]; value != nil {
			target.check(reader, sourceExpr{expr: value.Expr}, issues.report)
		}
	}

	err = decls.checkAssignments(root, mod.dir, config.VarFiles, issues.report)
	if err != nil {
		return err
	}

	err = decls.checkCalls(root, scope, runner, issues.report)
	if err != nil {
		return err
	}

	checkInlineConversions(groups, scope, issues.report)

	return issues.emit("The declared object type", func(message string, at hcl.Range) error {
		return runner.EmitIssue(r, message, at)
	})
}

type typeConstraint struct {
	expr     hcl.Expression
	typ      cty.Type
	defaults *typeexpr.Defaults
}

func constraintOf(attr *hcl.Attribute) typeConstraint {
	if attr == nil {
		return typeConstraint{}
	}

	return parseConstraint(attr.Expr)
}

func parseConstraint(expr hcl.Expression) typeConstraint {
	typ, defaults, diags := typeexpr.TypeConstraintWithDefaults(expr)
	if diags.HasErrors() {
		return typeConstraint{}
	}

	return typeConstraint{expr, typ, defaults}
}

func constantReader(files map[string]*hcl.File) expressionReader {
	return expressionReader{files: files, eval: func(expr hcl.Expression) (cty.Value, bool) {
		value, diags := expr.Value(nil)

		return value, !diags.HasErrors()
	}}
}

func (target typeConstraint) convert(value cty.Value) (cty.Value, bool) {
	if target.defaults != nil && !value.IsNull() {
		value = target.defaults.Apply(value)
	}

	converted, err := convert.Convert(value, target.typ)

	return converted, err == nil
}

// An unknown value can pass an unsafe cty conversion at plan time
// and fail once known. A discarded leaf does not affect the converted result.
func (target typeConstraint) acceptsAlternative(value cty.Value) bool {
	converted, ok := target.convert(value)
	if !ok || converted.IsWhollyKnown() {
		return ok
	}

	return value.Type().Equals(target.typ.WithoutOptionalAttributesDeep()) || convert.GetConversion(value.Type(), target.typ) != nil
}

func (target typeConstraint) acceptsInput(results alternativeResults, requireSuccess bool) bool {
	return (!requireSuccess || results.guaranteed) && target.acceptsResults(results)
}

func (target typeConstraint) acceptsResults(results alternativeResults) bool {
	if rows := results.sequenceRows(); rows != nil {
		switch {
		case target.typ.IsListType() || target.typ.IsSetType():
			return target.acceptsCollectionRows(rows)
		case target.typ.IsTupleType():
			return target.acceptsTupleRows(rows)
		}
	}

	if len(results.children) > 0 && results.value().Type().IsObjectType() && (target.typ.IsObjectType() || target.typ.IsMapType()) {
		return target.acceptsObjectChildren(results)
	}

	for _, possible := range results.values {
		if !target.acceptsAlternative(possible) {
			return false
		}
	}

	return len(results.values) > 0
}

func (target typeConstraint) child(typ cty.Type, key string) typeConstraint {
	child := typeConstraint{typ: typ}
	if target.defaults != nil {
		child.defaults = target.defaults.Children[key]
	}

	return child
}

func (target typeConstraint) acceptsCollectionRows(rows orderedRows) bool {
	element := target.child(target.typ.ElementType(), "")
	if element.typ.HasDynamicTypes() {
		// Terraform must find a common element type across the whole collection.
		return target.acceptsAlternative(cty.TupleVal(rows.possibleElements()))
	}

	for _, row := range rows {
		if !element.acceptsResults(row.body) && (row.required || len(row.body.values) != 0) {
			return false
		}
	}

	return true
}

// The constructor may know a child's alternatives more precisely than cty's
// placeholder for the complete object. Check the parent structure, then every
// retained member against the type and defaults it actually receives.
func (target typeConstraint) acceptsObjectChildren(results alternativeResults) bool {
	value := results.value()
	if _, ok := target.convert(value); !ok {
		return false
	}

	for name := range value.Type().AttributeTypes() {
		var element typeConstraint

		switch {
		case target.typ.IsMapType():
			element = target.child(target.typ.ElementType(), "")
		case target.typ.HasAttribute(name):
			element = target.child(target.typ.AttributeType(name), name)
		default:
			continue
		}

		child := results.traverse(hcl.Traversal{hcl.TraverseAttr{Name: name}})

		if !element.acceptsResults(child) {
			return false
		}
	}

	return true
}

// Tuple conversion requires the exact length and compatibility at each position.
func (target typeConstraint) acceptsTupleRows(rows orderedRows) bool {
	if len(rows) != target.typ.Length() {
		return false
	}

	for i, row := range rows {
		element := target.child(target.typ.TupleElementType(i), strconv.Itoa(i))

		if !row.required || row.unordered || !element.acceptsResults(row.body) {
			return false
		}
	}

	return true
}

// Keep the before-conversion value with its source. A known failed conversion
// is a Terraform error; it cannot silently discard a key.
func (target typeConstraint) check(reader expressionReader, source sourceExpr, report reportIssue) {
	if target.typ == cty.NilType || !containsObject(target.typ) {
		return
	}

	source = reader.conversionSource(source)
	if source.expr == nil {
		return
	}

	reader = source.reader(reader)
	value, ok := source.value(reader)

	if (!ok || !value.IsKnown()) && reader.evaluationEvidence(source.expr) != possibleValue {
		return
	}

	protected := (ok && value.ContainsMarked()) || reader.protectedLookup(source.expr)
	// An eager operand can fail on a protected input even when its value is
	// discarded by a lookup or selection and the observed result is public.
	if !protected && (reader.explicit || !ok || !value.IsWhollyKnown()) {
		protected, _ = reader.inputProtection(source.expr)
	}

	if !ok || protected {
		results := reader.reconstructAlternative(source.expr)

		// A declaration must receive a value for the configuration to succeed.
		// An inline convert can be bypassed inside try/can if its input
		// fails. Check its success independently of the possible values.
		if !target.acceptsInput(results, reader.explicit && (protected || results.hasChoices())) {
			return
		}
	} else {
		value, ok = target.publicConversionInput(reader, source.expr, value)
		if !ok {
			return
		}

		source.bound = value
	}

	reader.checkType(source, target.typ, report)
}

// An unknown host value can pass a conversion that the selected row cannot.
// Prefer public evidence for the recovered operand when it is available.
func (target typeConstraint) publicConversionInput(reader expressionReader, expr hcl.Expression, value cty.Value) (cty.Value, bool) {
	// The host can supply a folded object even when an unresolved guard could
	// make its selection fail. Such an error bypasses an explicit conversion.
	folded := reader.explicit && value.IsKnown() && reader.unresolvedInputs(expr, map[string]bool{})
	if folded || !value.IsKnown() || reader.explicit && !value.IsWhollyKnown() {
		results := reader.reconstructAlternative(expr)
		if folded && !results.guaranteed {
			return cty.NilVal, false
		}

		if known := results.value(); !value.IsKnown() && known.IsKnown() || results.hasChoices() {
			// A reconstructed tuple can validate the conversion without
			// identifying which source iteration supplied each diagnostic.
			if results.sequence != nil && !value.IsKnown() {
				known = value
			}

			return known, target.acceptsInput(results, reader.explicit)
		}
	}

	_, valid := target.convert(value)

	return value, valid
}

// The constraint decoder has already narrowed defaults embedded in optional().
// Walk the original type expression to recover those authored keys.
func (target typeConstraint) checkDefaults(reader expressionReader, report reportIssue) {
	if target.expr == nil || target.defaults == nil {
		return
	}

	var use *hcl.Range
	if hcljson.IsJSONExpression(target.expr) {
		use = target.expr.Range().Ptr()
	}

	checkOptionalDefaults(reader, target.expr, use, report)
}

func checkOptionalDefaults(reader expressionReader, expr hcl.Expression, use *hcl.Range, report reportIssue) {
	call, diags := hcl.ExprCall(expr)
	if diags.HasErrors() || len(call.Arguments) == 0 {
		return
	}

	arg := call.Arguments[0]
	switch call.Name {
	case "optional":
		if len(call.Arguments) > 1 {
			parseConstraint(arg).check(reader, sourceExpr{expr: call.Arguments[1], use: use}, report)
		}

		checkOptionalDefaults(reader, arg, use, report)
	case "map", "list", "set":
		checkOptionalDefaults(reader, arg, use, report)
	case "tuple":
		elements, _ := hcl.ExprList(arg)
		for _, elem := range elements {
			checkOptionalDefaults(reader, elem, use, report)
		}
	case "object":
		members, _ := hcl.ExprMap(arg)
		for _, member := range members {
			checkOptionalDefaults(reader, member.Value, use, report)
		}
	}
}

type variableDeclaration struct {
	target typeConstraint
	value  hcl.Expression
	stages []typeConstraint
}

func (decl *variableDeclaration) merge(attrs hcl.Attributes) {
	if typ := attrs["type"]; typ != nil {
		decl.target = constraintOf(typ)
	}

	if value := attrs["default"]; value != nil {
		decl.value = value.Expr
		decl.stages = nil
	}

	if decl.value != nil && decl.target.typ != cty.NilType && (attrs["default"] != nil || attrs["type"] != nil) {
		stage := decl.target
		// Terraform applies optional defaults while decoding a default and
		// its type in one block. Merging a new type or default alone uses
		// a plain cty conversion on the value from the preceding stage.
		if attrs["default"] == nil || attrs["type"] == nil {
			stage.defaults = nil
		}

		decl.stages = append(decl.stages, stage)
	}
}

func (decl *variableDeclaration) checkDefault(reader expressionReader, report reportIssue) {
	decl.target.checkDefaults(reader, report)

	if len(decl.stages) == 0 {
		return
	}

	raw, diags := decl.value.Value(nil)
	if diags.HasErrors() {
		return
	}

	source := sourceExpr{expr: decl.value, bound: raw}
	pending := discardedAttributes{}

	value := raw

	for i, stage := range decl.stages {
		if stage.expr != decl.target.expr {
			// An earlier constraint may already have supplied an optional
			// default before an override widened the variable's type.
			stage.checkDefaults(reader, pending.report)
		}

		converted, valid := stage.convert(value)
		if !valid {
			return
		}

		reader.checkType(source, stage.typ, pending.report)

		if i+1 < len(decl.stages) {
			source = reader.convertedDefault(source, converted.Type())
		}

		value = converted
	}

	for key, hint := range pending {
		report(key.name, hint, key.at)
	}
}

type convertedDefault struct {
	hcl.Expression

	authored shape
}

// Keep the original keys that reach the next conversion. Object types supply
// the complete set of present names (including defaults) for spelling hints.
// Sets can reorder and coalesce authored elements, but every one converts to
// the same element type. A set or list cannot subsequently convert to a tuple.
func (reader expressionReader) convertedDefault(source sourceExpr, result cty.Type) sourceExpr {
	if source.expr == nil || !containsObject(result) {
		return source
	}

	before := reader.read(source)
	after := shape{present: before.present, complete: before.complete}

	switch {
	case result.IsObjectType(), result.IsMapType():
		if result.IsObjectType() {
			after.complete = true
			after.present = map[string]bool{}

			for name := range result.AttributeTypes() {
				after.present[name] = true
			}
		}

		for member := range before.members {
			if !member.literal || !after.present[member.name] {
				continue
			}

			var field cty.Type
			if result.IsObjectType() {
				field = result.AttributeType(member.name)
			} else {
				field = result.ElementType()
			}

			member.value = reader.convertedDefault(member.value, field)
			after.items = append(after.items, member)
		}
	case result.IsTupleType(), result.IsListType(), result.IsSetType():
		for i, element := range before.indexedElements {
			var item cty.Type
			if result.IsTupleType() {
				item = result.TupleElementType(i)
			} else {
				item = result.ElementType()
			}

			after.elements = append(after.elements, reader.convertedDefault(element, item))
		}
	}

	return sourceExpr{expr: &convertedDefault{source.expr, after}}
}

type languageDeclarations struct {
	variables map[string]*variableDeclaration
	outputs   map[string]hcl.Attributes
	calls     map[string]hcl.Blocks
}

func declarations(groups map[string]hcl.Blocks) languageDeclarations {
	decls := languageDeclarations{map[string]*variableDeclaration{}, map[string]hcl.Attributes{}, map[string]hcl.Blocks{}}

	for _, layers := range groups {
		block := layers[0]
		switch block.Type {
		case "variable":
			decl := &variableDeclaration{}
			for _, layer := range layers {
				decl.merge(blockAttributes(layer, "type", "default"))
			}

			decls.variables[block.Labels[0]] = decl
		case "output":
			decls.outputs[block.Labels[0]] = mergedAttributes(layers, []string{"type", "value"})
		case "module":
			decls.calls[block.Labels[0]] = layers
		}
	}

	return decls
}

func blockAttributes(block *hcl.Block, names ...string) hcl.Attributes {
	schema := &hcl.BodySchema{}
	for _, name := range names {
		schema.Attributes = append(schema.Attributes, hcl.AttributeSchema{Name: name})
	}

	content, _, _ := block.Body.PartialContent(schema)

	return content.Attributes
}
