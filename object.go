package main

import (
	"fmt"
	"unicode/utf8"

	"github.com/agext/levenshtein"
	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
)

type reportIssue func(key, suggestion string, at hcl.Range)

type discardedKey struct {
	name string
	at   hcl.Range
}

// A configuration can produce many objects at one use. Keep a spelling hint
// only when it applies to every observation of the same discarded key there.
type discardedAttributes map[discardedKey]string

func (issues discardedAttributes) report(key, suggestion string, at hcl.Range) {
	finding := discardedKey{key, at}
	if previous, found := issues[finding]; found && previous != suggestion {
		suggestion = ""
	}

	issues[finding] = suggestion
}

func (issues discardedAttributes) emit(report func(string, hcl.Range) error) error {
	for key, suggestion := range issues {
		message := fmt.Sprintf("The provider's object type has no attribute %q.", key.name)
		if suggestion != "" {
			message += fmt.Sprintf(" Did you mean %q?", suggestion)
		}

		err := report(message, key.at)
		if err != nil {
			return err
		}
	}

	return nil
}

func (reader expressionReader) checkAttribute(expr sourceExpr, attr *tfjson.SchemaAttribute, report reportIssue) {
	if nested := attr.AttributeNestedType; nested != nil {
		reader.visitValues(expr, nested.NestingMode, func(value sourceExpr) {
			reader.checkObject(value, nested.Attributes, report)
		})

		return
	}

	want := attr.AttributeType
	switch {
	case want.IsObjectType():
		fields := make(map[string]*tfjson.SchemaAttribute)
		for name, ty := range want.AttributeTypes() {
			fields[name] = &tfjson.SchemaAttribute{AttributeType: ty}
		}

		reader.checkObject(expr, fields, report)
	case want.IsCollectionType():
		mode := tfjson.SchemaNestingModeList
		if want.IsMapType() {
			mode = tfjson.SchemaNestingModeMap
		}

		element := &tfjson.SchemaAttribute{AttributeType: want.ElementType()}

		reader.visitValues(expr, mode, func(value sourceExpr) {
			reader.checkAttribute(value, element, report)
		})
	case want.IsTupleType():
		items := reader.read(expr)
		if len(items.elements) == want.Length() {
			for i, item := range items.indexedElements {
				elem := &tfjson.SchemaAttribute{AttributeType: want.TupleElementType(i)}

				reader.checkAttribute(item, elem, report)
			}
		}
	}
}

func (reader expressionReader) visitValues(expr sourceExpr, mode tfjson.SchemaNestingMode, visit func(sourceExpr)) {
	switch mode {
	case tfjson.SchemaNestingModeGroup: // Only blocks support group nesting.
		return
	case tfjson.SchemaNestingModeSingle:
		visit(expr)
	case tfjson.SchemaNestingModeList, tfjson.SchemaNestingModeSet:
		items := reader.read(expr)
		for _, item := range items.indexedElements {
			visit(item)
		}
	case tfjson.SchemaNestingModeMap:
		items := reader.read(expr)
		for item := range items.members {
			if item.value.expr == nil {
				continue
			}

			visit(item.value)
		}
	}
}

func (reader expressionReader) checkObject(expr sourceExpr, fields map[string]*tfjson.SchemaAttribute, report reportIssue) {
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
				reader.checkAttribute(item.value, field, report)
			}

			continue
		}

		report(item.name, suggestions[item.name], item.keyRange)
	}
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
