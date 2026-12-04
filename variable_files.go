package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hcljson "github.com/hashicorp/hcl/v2/json"
)

func absoluteFrom(dir, name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}

	return filepath.Join(dir, name)
}

func readConfigFile(path, display string) (*hcl.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", display, err)
	}

	var (
		file  *hcl.File
		diags hcl.Diagnostics
	)
	if strings.HasSuffix(path, ".json") {
		file, diags = hcljson.Parse(data, display)
	} else {
		file, diags = hclsyntax.ParseConfig(data, display, hcl.InitialPos)
	}

	if diags.HasErrors() {
		return nil, fmt.Errorf("parsing %s: %w", display, diags)
	}

	return file, nil
}

func (decls languageDeclarations) checkAssignments(root, dir string, configured []string, report reportIssue) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("listing variable files: %w", err)
	}

	names := make(map[string]string)

	for _, entry := range entries {
		name := entry.Name()

		stem := strings.TrimSuffix(name, ".json")
		if !entry.IsDir() && (stem == "terraform.tfvars" || strings.HasSuffix(stem, ".auto.tfvars")) {
			names[filepath.Join(root, name)] = filepath.Join(dir, name)
		}
	}

	for _, name := range configured {
		names[absoluteFrom(root, name)] = absoluteFrom(dir, name)
	}

	for path, display := range names {
		file, err := readConfigFile(path, display)
		if err != nil {
			return err
		}

		attrs, diags := file.Body.JustAttributes()
		if diags.HasErrors() {
			return fmt.Errorf("reading variable assignments in %s: %w", display, diags)
		}

		reader := constantReader(map[string]*hcl.File{display: file})

		for name, attr := range attrs {
			if variable := decls.variables[name]; variable != nil {
				raw, diags := attr.Expr.Value(nil)
				if !diags.HasErrors() {
					variable.target.check(reader, sourceExpr{expr: attr.Expr, bound: raw}, declaredConversion, report)
				}
			}
		}
	}

	return nil
}
