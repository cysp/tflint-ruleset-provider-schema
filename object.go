package main

import (
	"fmt"
	"unicode/utf8"

	"github.com/agext/levenshtein"
	"github.com/hashicorp/hcl/v2"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/zclconf/go-cty/cty"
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

func (issues discardedAttributes) emit(subject string, report func(string, hcl.Range) error) error {
	for key, suggestion := range issues {
		message := fmt.Sprintf("%s has no attribute %q.", subject, key.name)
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
			checkObject(reader.read(value), nested.Attributes, writableAttribute, reader.checkAttribute, report)
		})

		return
	}

	reader.checkType(expr, attr.AttributeType, report)
}

func (reader expressionReader) checkType(expr sourceExpr, want cty.Type, report reportIssue) {
	switch {
	case want.IsObjectType():
		checkObject(reader.read(expr), want.AttributeTypes(), func(cty.Type) bool { return true }, reader.checkType, report)
	case want.IsCollectionType():
		mode := tfjson.SchemaNestingModeList
		if want.IsMapType() {
			mode = tfjson.SchemaNestingModeMap
		}

		element := want.ElementType()

		reader.visitValues(expr, mode, func(value sourceExpr) {
			reader.checkType(value, element, report)
		})
	case want.IsTupleType():
		items := reader.read(expr)
		if !items.partialElements && len(items.elements) == want.Length() {
			for i, item := range items.indexedElements {
				reader.checkType(item, want.TupleElementType(i), report)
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
		for item := range items.allElements {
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

func writableAttribute(attr *tfjson.SchemaAttribute) bool {
	return attr.Required || attr.Optional || !attr.Computed
}

func checkObject[T any](obj shape, fields map[string]T, writable func(T) bool, check func(sourceExpr, T, reportIssue), report reportIssue) {
	var suggestions map[string]string
	if obj.complete {
		suggestions = objectSuggestions(fields, obj.present, writable)
	}

	for item := range obj.members {
		if !item.literal {
			continue
		}

		if field, ok := fields[item.name]; ok {
			if item.value.expr != nil {
				check(item.value, field, report)
			}

			continue
		}

		report(item.name, suggestions[item.name], item.keyRange)
	}
}

func objectSuggestions[T any](fields map[string]T, present map[string]bool, writable func(T) bool) map[string]string {
	keysByReplacement := make(map[string][]string)

	for key := range present {
		if _, declared := fields[key]; declared {
			continue
		}

		if replacement := suggestion(key, fields, present, writable); replacement != "" {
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

func suggestion[T any](key string, fields map[string]T, present map[string]bool, writable func(T) bool) string {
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

		if present[field] || !writable(attr) {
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
