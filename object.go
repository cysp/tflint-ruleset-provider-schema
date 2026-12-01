package main

import (
	"fmt"
	"unicode/utf8"

	"github.com/agext/levenshtein"
	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
)

type reportIssue func(string, hcl.Range) error

func checkAttribute(expr hcl.Expression, attr *tfjson.SchemaAttribute, report reportIssue) error {
	expr = unwrapValue(expr)
	if nested := attr.AttributeNestedType; nested != nil {
		return visitValues(expr, nested.NestingMode, func(value hcl.Expression) error {
			return checkObject(unwrapValue(value), nested.Attributes, report)
		})
	}

	want := attr.AttributeType
	switch {
	case want.IsObjectType():
		fields := make(map[string]*tfjson.SchemaAttribute)
		for name, ty := range want.AttributeTypes() {
			fields[name] = &tfjson.SchemaAttribute{AttributeType: ty}
		}

		return checkObject(expr, fields, report)
	case want.IsCollectionType():
		mode := tfjson.SchemaNestingModeList
		if want.IsMapType() {
			mode = tfjson.SchemaNestingModeMap
		}

		element := &tfjson.SchemaAttribute{AttributeType: want.ElementType()}

		return visitValues(expr, mode, func(value hcl.Expression) error {
			return checkAttribute(value, element, report)
		})
	case want.IsTupleType():
		items, _ := hcl.ExprList(expr)
		if len(items) == want.Length() {
			for i, item := range items {
				elem := &tfjson.SchemaAttribute{AttributeType: want.TupleElementType(i)}

				err := checkAttribute(item, elem, report)
				if err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func visitValues(expr hcl.Expression, mode tfjson.SchemaNestingMode, visit func(hcl.Expression) error) error {
	switch mode {
	case tfjson.SchemaNestingModeGroup: // Only blocks support group nesting.
		return nil
	case tfjson.SchemaNestingModeSingle:
		return visit(expr)
	case tfjson.SchemaNestingModeList, tfjson.SchemaNestingModeSet:
		items, _ := hcl.ExprList(expr)
		for _, item := range items {
			err := visit(item)
			if err != nil {
				return err
			}
		}
	case tfjson.SchemaNestingModeMap:
		items, _, _ := objectItems(expr)
		for _, item := range items {
			if item.value == nil {
				continue
			}

			err := visit(item.value)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func checkObject(expr hcl.Expression, fields map[string]*tfjson.SchemaAttribute, report reportIssue) error {
	items, present, allLiteral := objectItems(expr)

	var suggestions map[string]string
	if allLiteral {
		suggestions = objectSuggestions(fields, present)
	}

	for _, item := range items {
		if !item.literal {
			continue
		}

		if field, ok := fields[item.name]; ok {
			if item.value != nil {
				err := checkAttribute(item.value, field, report)
				if err != nil {
					return err
				}
			}

			continue
		}

		message := fmt.Sprintf("The provider's object type has no attribute %q.", item.name)
		if replacement := suggestions[item.name]; replacement != "" {
			message += fmt.Sprintf(" Did you mean %q?", replacement)
		}

		err := report(message, item.keyRange)
		if err != nil {
			return err
		}
	}

	return nil
}

func objectSuggestions(fields map[string]*tfjson.SchemaAttribute, present map[string]bool) map[string]string {
	keysByReplacement := make(map[string][]string)

	for key := range present {
		if _, declared := fields[key]; declared {
			continue
		}

		if replacement := suggestion(key, fields, present); replacement != "" {
			keysByReplacement[replacement] = append(keysByReplacement[replacement], key)
		}
	}

	suggestions := make(map[string]string)

	for replacement, keys := range keysByReplacement {
		if len(keys) == 1 {
			suggestions[keys[0]] = replacement
		}
	}

	return suggestions
}

func suggestion(key string, fields map[string]*tfjson.SchemaAttribute, present map[string]bool) string {
	// Two edits allow a transposition. Be more conservative for short names.
	const (
		maxDistance  = 2
		runesPerEdit = 2
	)

	best := min(maxDistance, (utf8.RuneCountInString(key)-1)/runesPerEdit)

	var name string

	eligible := 0

	for field, attr := range fields {
		distance := levenshtein.Distance(key, field, nil)
		if distance > best {
			continue
		}

		if distance < best {
			best = distance
			eligible = 0
		}

		if present[field] || attr.Computed && !attr.Optional && !attr.Required {
			continue
		}

		name = field
		eligible++
	}

	if eligible != 1 {
		return ""
	}

	return name
}
