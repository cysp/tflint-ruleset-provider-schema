package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	goversion "github.com/hashicorp/go-version"
	"github.com/hashicorp/hcl/v2"
	tfaddr "github.com/hashicorp/terraform-registry-address"
	"github.com/terraform-linters/tflint-plugin-sdk/hclext"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
)

//nolint:tagliatelle // Terraform defines the manifest field names.
type installedModule struct {
	Key     string `json:"Key"`
	Source  string `json:"Source"`
	Version string `json:"Version"`
	Dir     string `json:"Dir"`
}

func installedModules(root string) (map[string]installedModule, error) {
	dir := os.Getenv("TF_DATA_DIR")
	if dir == "" {
		dir = ".terraform"
	}

	data, err := fs.ReadFile(os.DirFS(absoluteFrom(root, dir)), "modules/modules.json")
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]installedModule{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("reading installed module manifest: %w", err)
	}

	var manifest struct {
		Modules []installedModule `json:"Modules"` //nolint:tagliatelle // Terraform defines the manifest field names.
	}

	err = json.Unmarshal(data, &manifest)
	if err != nil {
		return nil, fmt.Errorf("decoding installed module manifest: %w", err)
	}

	installed := make(map[string]installedModule, len(manifest.Modules))
	for _, record := range manifest.Modules {
		installed[record.Key] = record
	}

	return installed, nil
}

func moduleString(reader expressionReader, attr *hcl.Attribute) string {
	if attr == nil {
		return ""
	}

	if literal, ok := literalString(attr.Expr); ok {
		return literal
	}

	value, ok := reader.selectorValue(attr.Expr)
	if !ok || value.IsMarked() || !value.IsKnown() || value.IsNull() || value.Type() != cty.String {
		return ""
	}

	return value.AsString()
}

// Terraform's module listing normalizes remote package addresses and checks
// the manifest against the current configuration. Consult it only for literal
// addresses whose installation cannot be matched directly (e.g. VCS shorthand).
func resolvedModuleSources(root string) map[string]string {
	cmd := exec.Command("terraform", "modules", "-json") //nolint:noctx // TFLint does not provide an inspection context.
	cmd.Dir = root

	data, err := cmd.Output()
	if err != nil {
		return nil
	}

	var listing struct {
		Modules []installedModule `json:"modules"`
	}

	err = json.Unmarshal(data, &listing)
	if err != nil {
		return nil
	}

	sources := make(map[string]string, len(listing.Modules))
	for _, installed := range listing.Modules {
		sources[installed.Key] = installed.Source
	}

	return sources
}

func (record installedModule) directory(root string, sourceAttr, constraint *hcl.Attribute, reader expressionReader, resolved func() map[string]string) string {
	source := moduleString(reader, sourceAttr)
	if source == "" {
		return ""
	}

	local := strings.ReplaceAll(source, `\`, "/")
	if strings.HasPrefix(local, "./") || strings.HasPrefix(local, "../") {
		return absoluteFrom(root, local)
	}

	if record.Dir == "" || record.Source == "" {
		return ""
	}

	if filepath.IsAbs(source) {
		// Terraform records absolute paths as installed file packages.
		fileURL, err := url.Parse("file://" + filepath.ToSlash(source))
		if err != nil {
			return ""
		}

		source = fileURL.String()
	} else {
		address, err := tfaddr.ParseModuleSource(source)
		if err == nil {
			source = address.String()
		}
	}

	if record.Source != source {
		// A computed source could have been evaluated with different inputs
		// by the two tools. Only a literal is independent of those inputs.
		if _, literal := literalString(sourceAttr.Expr); !literal || resolved()[record.Key] != record.Source {
			return ""
		}
	}

	if constraint != nil {
		requirement, err := goversion.NewConstraint(moduleString(reader, constraint))

		selected, parseErr := goversion.NewVersion(record.Version)
		if err != nil || parseErr != nil || !requirement.Check(selected) {
			return ""
		}
	}

	return absoluteFrom(root, record.Dir)
}

func variableTypes(dir string) (map[string]*variableDeclaration, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]*variableDeclaration{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("listing called module %s: %w", dir, err)
	}

	files := map[string]*hcl.File{}

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.TrimSuffix(name, ".json"), ".tf") {
			continue
		}

		path := filepath.Join(dir, name)

		file, err := readConfigFile(path, path)
		if err != nil {
			return nil, err
		}

		files[path] = file
	}

	groups, err := moduleBlockGroups(files)
	if err != nil {
		return nil, err
	}

	return declarations(groups).variables, nil
}

type moduleInstances map[string][]*hclext.BodyContent

type moduleCallInputs struct {
	name    string
	primary string
	repeat  repetition
	args    hcl.Attributes
	targets map[string]*variableDeclaration
}

func (decls languageDeclarations) checkCalls(root string, scope evaluationScope, runner tflint.Runner, report reportIssue) error {
	if len(decls.calls) == 0 {
		return nil
	}

	installed, err := installedModules(root)
	if err != nil {
		return err
	}

	reader := scope.reader()
	resolved := sync.OnceValue(func() map[string]string { return resolvedModuleSources(root) })
	cache := map[string]map[string]*variableDeclaration{}
	grouped := map[string][]moduleCallInputs{}

	for name, blocks := range decls.calls {
		meta := mergedAttributes(blocks, []string{"source", "version", "count", "for_each"})

		dir := installed[name].directory(root, meta["source"], meta["version"], reader, resolved)
		if dir == "" {
			continue
		}

		targets, found := cache[dir]
		if !found {
			targets, err = variableTypes(dir)
			if err != nil {
				return err
			}

			cache[dir] = targets
		}

		if len(targets) == 0 {
			continue
		}

		args := moduleArguments(blocks, targets)

		if len(args) == 0 {
			continue
		}

		signature := strings.Join(slices.Sorted(maps.Keys(args)), "\x00")
		grouped[signature] = append(grouped[signature], moduleCallInputs{
			name: name, primary: blocks[0].DefRange.Filename, repeat: repetitionFrom(meta),
			args: args, targets: targets,
		})
	}

	// A host request expands all calls for the requested arguments. Process
	// each schema together so only one full expansion needs to stay in memory.
	for _, calls := range grouped {
		expand := sync.OnceValue(func() moduleInstances { return expandedModuleArguments(runner, calls[0].args) })
		for _, call := range calls {
			call.check(expand, scope, reader, report)
		}
	}

	return nil
}

// Terraform merges each escape block into its module's input arguments before
// applying the next override. Repetition and source still come from the outer block.
func moduleArguments(blocks hcl.Blocks, targets map[string]*variableDeclaration) hcl.Attributes {
	schema := &hcl.BodySchema{}

	for name, variable := range targets {
		if typ := variable.target.typ; typ != cty.NilType && containsObject(typ) {
			schema.Attributes = append(schema.Attributes, hcl.AttributeSchema{Name: name})
		}
	}

	attrs := hcl.Attributes{}

	for _, block := range blocks {
		escapes, body, _ := block.Body.PartialContent(&hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "_"}}})
		for _, escape := range escapes.Blocks {
			body = hcl.MergeBodies([]hcl.Body{body, escape.Body})
		}

		content, _, _ := body.PartialContent(schema)
		maps.Copy(attrs, content.Attributes)
	}

	return attrs
}

func mergedAttributes(blocks hcl.Blocks, names []string) hcl.Attributes {
	attrs := hcl.Attributes{}
	for _, block := range blocks {
		maps.Copy(attrs, blockAttributes(block, names...))
	}

	return attrs
}

func (call moduleCallInputs) check(expand func() moduleInstances, scope evaluationScope, reader expressionReader, report reportIssue) {
	ordinal := 0

	for instance := range call.repeat.instances(scope, reader) {
		reader.eval = instance.evaluate

		for key, attr := range call.args {
			source := sourceExpr{expr: attr.Expr}
			if attr.Range.Filename == call.primary && call.repeat.bindsPrimary(call.primary) && !instance.unbound && instance.dependsOnIterator(attr.Expr) && !instance.deferred(attr.Expr) {
				if bodies := expand()[call.name]; ordinal < len(bodies) {
					source.bound = attributeValue(bodies[ordinal], attr)
				}
			}

			call.targets[key].target.check(reader, source, report)
		}

		ordinal++
	}
}

func expandedModuleArguments(runner tflint.Runner, attrs hcl.Attributes) moduleInstances {
	direct := hclext.BodySchema{}
	for name := range attrs {
		direct.Attributes = append(direct.Attributes, hclext.AttributeSchema{Name: name})
	}

	// TFLint adds a dynamic block to every expansion schema. HCL JSON
	// prefers an explicitly requested attribute, preserving the module input.
	module := direct
	if attrs["dynamic"] == nil {
		module.Attributes = append(module.Attributes, hclext.AttributeSchema{Name: "dynamic"})
	}

	escaped := module
	includeEscapeBlock(&escaped)

	expand := func(body *hclext.BodySchema) *hclext.BodyContent {
		content, err := runner.GetModuleContent(&hclext.BodySchema{Blocks: []hclext.BlockSchema{{Type: "module", LabelNames: []string{"name"}, Body: body}}}, nil)
		if err != nil {
			return nil
		}

		return content
	}

	content := expand(&escaped)
	if content == nil {
		// One escape that fails to expand can withhold all calls from the
		// host. Direct arguments can still have independent bindings.
		content = expand(&module)
	}

	if content == nil && attrs["dynamic"] == nil {
		// The extra dynamic attribute itself can be unavailable to TFLint.
		content = expand(&direct)
	}

	results := moduleInstances{}

	if content != nil {
		for _, block := range content.Blocks {
			results[block.Labels[0]] = append(results[block.Labels[0]], mergeExpandedEscape(block.Body))
		}
	}

	return results
}
