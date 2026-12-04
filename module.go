package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/gohcl"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	tfjson "github.com/hashicorp/terraform-json"
	tfaddr "github.com/hashicorp/terraform-registry-address"
	"github.com/terraform-linters/tflint-plugin-sdk/logger"
	"github.com/terraform-linters/tflint-plugin-sdk/terraform/lang/marks"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
)

type repetition struct{ count, forEach hcl.Expression }

// TFLint expands each declaration before merging overrides. Only the original
// repetition can establish the ordinal of a bound argument from the primary.
func (r repetition) bindsPrimary(filename string) bool {
	r = r.effective()

	return (r.count == nil || r.count.Range().Filename == filename) && (r.forEach == nil || r.forEach.Range().Filename == filename)
}

// Terraform rejects count and for_each together in a declaration. When
// separate override layers supply them, instance expansion uses count.
func (r repetition) effective() repetition {
	if r.count != nil && r.forEach != nil && r.count.Range().Filename != r.forEach.Range().Filename {
		r.forEach = nil
	}

	return r
}

func repetitionFrom(attrs hcl.Attributes) repetition {
	var repeat repetition
	if attr := attrs["count"]; attr != nil {
		repeat.count = attr.Expr
	}

	if attr := attrs["for_each"]; attr != nil {
		repeat.forEach = attr.Expr
	}

	return repeat
}

type (
	resourceName   struct{ typ, name string }
	resourceConfig struct {
		repetition

		primary  string
		provider hcl.Expression
		bodies   []hcl.Body
	}
	providerSource struct {
		address  string
		evaluate func() string
	}
	module struct {
		dir                string
		files              map[string]*hcl.File
		locals             hcl.Attributes
		variables          map[string]cty.Value
		hasInputValidation bool
		resources          map[resourceName]resourceConfig
		providers          map[string]providerSource
	}
)

// A finding belongs to the root that authored the conversion. TFLint
// rewrites child-module diagnostics to the inputs that called the module.
func readRootModule(runner tflint.Runner) (module, string, error) {
	path, err := runner.GetModulePath()
	if err != nil {
		return module{}, "", fmt.Errorf("reading module path: %w", err)
	}

	if !path.IsRoot() {
		return module{}, "", nil
	}

	mod, err := readModule(runner)
	if err != nil || len(mod.files) == 0 {
		return mod, "", err
	}

	original, err := runner.GetOriginalwd()
	if err != nil {
		return mod, "", fmt.Errorf("reading original working directory: %w", err)
	}

	return mod, absoluteFrom(original, mod.dir), nil
}

func readModule(runner tflint.Runner) (module, error) {
	files, err := runner.GetFiles()
	if err != nil {
		return module{}, fmt.Errorf("reading module files: %w", err)
	}

	mod := module{
		files:     files,
		locals:    hcl.Attributes{},
		variables: map[string]cty.Value{},
		resources: make(map[resourceName]resourceConfig),
		providers: make(map[string]providerSource),
	}

	paths := moduleFileOrder(files)
	if len(paths) == 0 {
		return mod, nil
	}

	mod.dir = filepath.Dir(paths[0])

	for _, path := range paths {
		content, _, diags := files[path].Body.PartialContent(&hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{
			{Type: "resource", LabelNames: []string{"type", "name"}},
			{Type: "terraform"},
			{Type: "locals"},
			{Type: "variable", LabelNames: []string{"name"}},
		}})
		if diags.HasErrors() {
			return mod, fmt.Errorf("reading %s: %w", path, diags)
		}

		for _, block := range content.Blocks {
			switch block.Type {
			case "resource":
				err = mod.addResource(block)
			case "variable":
				mod.hasInputValidation = mod.hasInputValidation || hasValidationBlock(block)
				mod.addVariable(block)
			case "locals":
				attrs, diags := block.Body.JustAttributes()
				if diags.HasErrors() {
					return mod, fmt.Errorf("reading locals in %s: %w", path, diags)
				}

				maps.Copy(mod.locals, attrs)
			case "terraform":
				err = mod.addRequiredProviders(runner, block.Body)
			}

			if err != nil {
				return mod, err
			}
		}
	}

	return mod, nil
}

// Terraform applies override files last, in lexical order within each group.
func moduleFileOrder(files map[string]*hcl.File) []string {
	var primary, overrides []string

	for _, path := range slices.Sorted(maps.Keys(files)) {
		base := strings.TrimSuffix(filepath.Base(path), ".json")
		if base == "override.tf" || strings.HasSuffix(base, "_override.tf") {
			overrides = append(overrides, path)
		} else {
			primary = append(primary, path)
		}
	}

	return append(primary, overrides...)
}

func hasValidationBlock(block *hcl.Block) bool {
	body, _, diags := block.Body.PartialContent(&hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "validation"}}})

	return diags.HasErrors() || len(body.Blocks) != 0
}

// The declaration supplies a public type and any marks even when TFLint
// withholds the value. Overrides replace each supplied argument separately.
func (m module) addVariable(block *hcl.Block) {
	name := block.Labels[0]

	input, declared := m.variables[name]
	if !declared {
		input = cty.DynamicVal
	}

	attrs := blockAttributes(block, "type", "sensitive", "ephemeral", "nullable")
	typ := input.Type()

	if attr := attrs["type"]; attr != nil {
		typ = constraintOf(attr).typ
		if typ == cty.NilType {
			typ = cty.DynamicPseudoType
		}
	}

	protection := input.Marks()
	if protection == nil {
		protection = cty.ValueMarks{}
	}

	for flag, mark := range map[string]any{"sensitive": marks.Sensitive, "ephemeral": marks.Ephemeral} {
		if attr := attrs[flag]; attr != nil {
			var enabled bool

			diags := gohcl.DecodeExpression(attr.Expr, nil, &enabled)
			if !diags.HasErrors() && !enabled {
				delete(protection, mark)
			} else {
				protection[mark] = struct{}{}
			}
		}
	}

	declaration, _ := input.Unmark()
	nonNull := declaration.Range().DefinitelyNotNull()

	if attr := attrs["nullable"]; attr != nil {
		var nullable bool

		diags := gohcl.DecodeExpression(attr.Expr, nil, &nullable)
		nonNull = !diags.HasErrors() && !nullable
	}

	value := cty.UnknownVal(typ.WithoutOptionalAttributesDeep())
	if nonNull {
		value = value.RefineNotNull()
	}

	m.variables[name] = value.WithMarks(protection)
}

func (m module) addRequiredProviders(runner tflint.Runner, body hcl.Body) error {
	settings, _, diags := body.PartialContent(&hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "required_providers"}}})
	if diags.HasErrors() {
		return fmt.Errorf("reading Terraform settings: %w", diags)
	}

	for _, required := range settings.Blocks {
		attrs, diags := required.Body.JustAttributes()
		if diags.HasErrors() {
			return fmt.Errorf("reading provider requirements: %w", diags)
		}

		for local, attr := range attrs {
			m.providers[local] = requiredProvider(runner, local, attr.Expr)
		}
	}

	return nil
}

// Terraform separates resource meta-arguments before merging the escape block
// into the same declaration. File overrides apply to that combined body.
func (m module) addResource(block *hcl.Block) error {
	meta, body, diags := block.Body.PartialContent(&hcl.BodySchema{
		Attributes: []hcl.AttributeSchema{{Name: "count"}, {Name: "for_each"}, {Name: "provider"}, {Name: "depends_on"}},
		Blocks: []hcl.BlockHeaderSchema{
			{Type: "locals"},
			{Type: "lifecycle"},
			{Type: "connection"},
			{Type: "provisioner", LabelNames: []string{"type"}},
			{Type: "_"},
		},
	})
	if diags.HasErrors() {
		return fmt.Errorf("reading resource %s.%s: %w", block.Labels[0], block.Labels[1], diags)
	}

	name := resourceName{block.Labels[0], block.Labels[1]}

	resource := m.resources[name]
	if len(resource.bodies) == 0 {
		resource.primary = block.DefRange.Filename
	}

	if attr := meta.Attributes["count"]; attr != nil {
		resource.count = attr.Expr
	}

	if attr := meta.Attributes["for_each"]; attr != nil {
		resource.forEach = attr.Expr
	}

	if attr := meta.Attributes["provider"]; attr != nil {
		resource.provider = attr.Expr
	}

	for _, escaped := range meta.Blocks.OfType("_") {
		body = hcl.MergeBodies([]hcl.Body{body, escaped.Body})
	}

	resource.bodies = append(resource.bodies, body)
	m.resources[name] = resource

	return nil
}

func impliedProvider(local string) string {
	if local == "terraform" {
		return "terraform.io/builtin/terraform"
	}

	return "registry.terraform.io/hashicorp/" + local
}

func requiredProvider(runner tflint.Runner, local string, requirement hcl.Expression) providerSource {
	// Terraform takes the last source in an entry. Evaluate it only if the
	// effective requirement survives overrides and is used by a resource.
	pairs, _ := hcl.ExprMap(requirement)
	for _, pair := range slices.Backward(pairs) {
		key, diags := pair.Key.Value(nil)
		if diags.HasErrors() || !key.RawEquals(cty.StringVal("source")) {
			continue
		}

		if source, literal := literalString(pair.Value); literal {
			return providerSource{address: canonicalProviderAddress(source)}
		}

		return providerSource{
			evaluate: sync.OnceValue(func() string {
				var address string

				err := runner.EvaluateExpr(pair.Value, &address, nil)
				if err != nil {
					// The SDK also returns evaluation diagnostics as plain errors.
					// This failure leaves only this provider's address unresolved.
					logger.Debug("Skipping resources with an unresolved provider source", "provider", local, "error", err)

					return ""
				}

				return canonicalProviderAddress(address)
			}),
		}
	}

	return providerSource{address: impliedProvider(local)}
}

func canonicalProviderAddress(value string) string {
	addr, err := tfaddr.ParseProviderSource(value)
	if err != nil {
		return ""
	}

	if !addr.HasKnownNamespace() {
		addr.Namespace = "hashicorp"
	}

	return addr.String()
}

func providerLocalName(resourceType string, providerRef hcl.Expression) string {
	if providerRef == nil {
		local, _, _ := strings.Cut(resourceType, "_")

		return local
	}

	ref, diags := hcl.AbsTraversalForExpr(providerRef)
	if !diags.HasErrors() {
		return ref.RootName()
	}

	// Legacy native configurations can quote the traversal.
	quoted, ok := literalString(providerRef)
	if !ok {
		return ""
	}

	at := providerRef.Range()

	ref, diags = hclsyntax.ParseTraversalAbs([]byte(quoted), at.Filename, at.Start)
	if diags.HasErrors() {
		return ""
	}

	return ref.RootName()
}

func (m module) resourceSchema(resourceType string, providerRef hcl.Expression, schemas map[string]*tfjson.ProviderSchema) *tfjson.SchemaBlock {
	local := providerLocalName(resourceType, providerRef)
	if local == "" {
		return nil
	}

	source, ok := m.providers[local]
	if !ok {
		source.address = impliedProvider(local)
	}

	if source.evaluate == nil {
		provider := schemas[source.address]
		if provider == nil || provider.ResourceSchemas[resourceType] == nil {
			return nil
		}

		return provider.ResourceSchemas[resourceType].Block
	}

	// Terraform and TFLint may evaluate the same source with different
	// inputs. Only one installed provider may claim this resource type.
	var (
		owner  string
		schema *tfjson.Schema
	)

	for addr, provider := range schemas {
		if candidate := provider.ResourceSchemas[resourceType]; candidate != nil {
			if schema != nil {
				return nil
			}

			owner, schema = addr, candidate
		}
	}

	if schema == nil {
		return nil
	}

	address := source.evaluate()
	if address == "" {
		return nil
	}

	if address != owner {
		logger.Debug("Skipping resource because the computed provider source does not match the installed schema",
			"resource_type", resourceType, "evaluated_provider", address, "schema_provider", owner)

		return nil
	}

	return schema.Block
}
