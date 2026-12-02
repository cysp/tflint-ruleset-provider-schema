package main

import (
	"fmt"
	"unicode/utf8"

	"github.com/agext/levenshtein"
	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
)

type reportIssue func(string, hcl.Range) error

func (reader expressionReader) checkAttribute(expr sourceExpr, attr *tfjson.SchemaAttribute, report reportIssue) error {
	if nested := attr.AttributeNestedType; nested != nil {
		return reader.visitValues(expr, nested.NestingMode, func(value sourceExpr) error {
			return reader.checkObject(value, nested.Attributes, report)
		})
	}

	want := attr.AttributeType
	switch {
	case want.IsObjectType():
		fields := make(map[string]*tfjson.SchemaAttribute)
		for name, ty := range want.AttributeTypes() {
			fields[name] = &tfjson.SchemaAttribute{AttributeType: ty}
		}

		return reader.checkObject(expr, fields, report)
	case want.IsCollectionType():
		mode := tfjson.SchemaNestingModeList
		if want.IsMapType() {
			mode = tfjson.SchemaNestingModeMap
		}

		element := &tfjson.SchemaAttribute{AttributeType: want.ElementType()}

		return reader.visitValues(expr, mode, func(value sourceExpr) error {
			return reader.checkAttribute(value, element, report)
		})
	case want.IsTupleType():
		items := reader.read(expr)
		if len(items.elements) == want.Length() {
			for i, item := range items.indexedElements {
				elem := &tfjson.SchemaAttribute{AttributeType: want.TupleElementType(i)}

				err := reader.checkAttribute(item, elem, report)
				if err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func (reader expressionReader) visitValues(expr sourceExpr, mode tfjson.SchemaNestingMode, visit func(sourceExpr) error) error {
	switch mode {
	case tfjson.SchemaNestingModeGroup: // Only blocks support group nesting.
		return nil
	case tfjson.SchemaNestingModeSingle:
		return visit(expr)
	case tfjson.SchemaNestingModeList, tfjson.SchemaNestingModeSet:
		items := reader.read(expr)
		for _, item := range items.indexedElements {
			err := visit(item)
			if err != nil {
				return err
			}
		}
	case tfjson.SchemaNestingModeMap:
		items := reader.read(expr)
		for item := range items.members {
			if item.value.expr == nil {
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

func (reader expressionReader) checkObject(expr sourceExpr, fields map[string]*tfjson.SchemaAttribute, report reportIssue) error {
	obj := reader.read(expr)

	var suggestions map[string]string
	if obj.complete {
		suggestions = objectSuggestions(fields, obj.present)
	}

	for item := range obj.members {
		if !item.literal {
			continue
		}

		if field, ok := fields[item.name]; ok {
			if item.value.expr != nil {
				err := reader.checkAttribute(item.value, field, report)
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
