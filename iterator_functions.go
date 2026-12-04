package main

import (
	"errors"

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

	return map[string]function.Function{
		"lower": stdlib.LowerFunc, "core::lower": stdlib.LowerFunc,
		"lookup": lookup, "core::lookup": lookup,
	}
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
