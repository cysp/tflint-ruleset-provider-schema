package main

import (
	"errors"
	"maps"
	"strings"
	"unicode"

	"github.com/hashicorp/hcl/v2"
	"github.com/zclconf/go-cty/cty"
	"github.com/zclconf/go-cty/cty/convert"
	"github.com/zclconf/go-cty/cty/function"
	"github.com/zclconf/go-cty/cty/function/stdlib"
)

// TFLint evaluates module expressions from their source bytes. A subtree
// reading an iterator needs HCL to call these functions in its lexical scope.
var iteratorFunctions = newIteratorFunctions() //nolint:gochecknoglobals // All lexical scopes share immutable function declarations.

func newIteratorFunctions() map[string]function.Function {
	lookup := function.New(&function.Spec{
		Params: []function.Parameter{
			{Name: "collection", Type: cty.DynamicPseudoType, AllowMarked: true},
			{Name: "key", Type: cty.String},
		},
		VarParam: &function.Parameter{Name: "default", Type: cty.DynamicPseudoType, AllowDynamicType: true, AllowUnknown: true, AllowNull: true, AllowMarked: true},
		Type:     function.StaticReturnType(cty.DynamicPseudoType),
		Impl:     lookupIteratorValue,
	})

	// Terraform uses these go-cty implementations. Case mapping and
	// grapheme widths can differ between the host and plugin Unicode tables.
	functions := map[string]function.Function{
		"chomp":      stdlib.ChompFunc,
		"element":    stdlib.ElementFunc,
		"slice":      stdlib.SliceFunc,
		"zipmap":     stdlib.ZipmapFunc,
		"format":     portableStringFunction(stdlib.FormatFunc),
		"indent":     stdlib.IndentFunc,
		"join":       stdlib.JoinFunc,
		"jsondecode": stdlib.JSONDecodeFunc,
		"lookup":     lookup,
		"lower":      portableStringFunction(stdlib.LowerFunc),
		"split":      stdlib.SplitFunc,
		"strrev":     portableStringFunction(stdlib.ReverseFunc),
		"substr":     portableStringFunction(stdlib.SubstrFunc),
		"title":      portableStringFunction(stdlib.TitleFunc),
		"trim":       stdlib.TrimFunc,
		"trimprefix": stdlib.TrimPrefixFunc,
		"trimspace":  stdlib.TrimSpaceFunc,
		"trimsuffix": stdlib.TrimSuffixFunc,
		"upper":      portableStringFunction(stdlib.UpperFunc),
	}

	scoped := maps.Clone(functions)
	for name, function := range functions {
		scoped["core::"+name] = function
	}

	return scoped
}

// Restrict local evaluation to scalar operands whose rendering, case and
// grapheme boundaries agree across the supported Terraform binaries.
func portableStringFunction(operation function.Function) function.Function {
	return function.New(&function.Spec{
		Params: operation.Params(), VarParam: operation.VarParam(), Type: function.StaticReturnType(cty.String),
		Impl: func(args []cty.Value, _ cty.Type) (cty.Value, error) {
			for _, arg := range args {
				if !arg.Type().IsPrimitiveType() || !arg.IsKnown() {
					return cty.UnknownVal(cty.String), nil
				}

				if arg.Type() == cty.String && !arg.IsNull() && strings.IndexFunc(arg.AsString(), func(char rune) bool { return char > unicode.MaxASCII }) >= 0 {
					return cty.UnknownVal(cty.String), nil
				}
			}

			return operation.Call(args)
		},
	})
}

const lookupWithDefault = 3

var errInvalidLookup = errors.New("invalid lookup arguments")

// Terraform accepts an omitted or null default. Only the selected member
// needs to be known. The function parameter propagates the key's marks.
func lookupIteratorValue(args []cty.Value, _ cty.Type) (cty.Value, error) {
	source := args[0]

	typ := source.Type()
	if len(args) > lookupWithDefault || !typ.IsObjectType() && !typ.IsMapType() {
		return cty.NilVal, errInvalidLookup
	}

	var fallback cty.Value
	if len(args) == lookupWithDefault {
		fallback = args[2]

		if typ.IsMapType() {
			// Terraform validates the default even when the key exists.
			var err error

			fallback, err = convert.Convert(fallback, typ.ElementType())
			if err != nil {
				return cty.NilVal, errInvalidLookup
			}
		}
	}

	value, diags := hcl.Index(source, args[1], nil)
	if !diags.HasErrors() {
		return value, nil
	}

	if fallback == cty.NilVal {
		return cty.NilVal, errInvalidLookup
	}

	return fallback.WithSameMarks(source), nil
}
