package vocabulary

import (
	"maps"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/integration/service"
)

// builtin is what the document says of a built-in type.
type builtin struct {
	description string
	schema      map[string]any
}

func text(extra map[string]any) map[string]any {
	s := map[string]any{"type": "string"}
	maps.Copy(s, extra)
	return s
}

func list(item string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": item}}
}

// builtins are the built-in placeholder types, every parameter type of
// step/expression and the two blocks, by name.
func builtins() map[string]builtin {
	statuses := make([]any, len(service.Statuses))
	for i, s := range service.Statuses {
		statuses[i] = string(s)
	}
	return map[string]builtin{
		"string":    {"Quoted text, such as \"main\"; a quote inside is written \\\".", text(nil)},
		"int":       {"A whole number, unquoted, such as 128.", map[string]any{"type": "integer"}},
		"float":     {"A number, unquoted, with an optional fraction, such as 0.75.", map[string]any{"type": "number"}},
		"bool":      {"true or false, unquoted.", map[string]any{"type": "boolean"}},
		"url":       {"A quoted absolute URL, such as \"https://nexus.local\".", text(map[string]any{"format": "uri"})},
		"status":    {"The status of a workflow or a job, unquoted, the same on every service.", text(map[string]any{"enum": statuses})},
		"glob":      {"A quoted glob: * matches any run of characters, / included, and ? one character; [, ] and \\ are refused.", text(map[string]any{"pattern": `^[^\[\]\\]*$`})},
		"regexp":    {"A quoted regular expression in Go's syntax, which must compile.", text(map[string]any{"format": "regex"})},
		"duration":  {"A length of time, unquoted, in Go's notation, such as 90s or 1h30m.", text(map[string]any{"format": "duration"})},
		"date":      {"A calendar date, unquoted, such as 2026-11-22.", text(map[string]any{"format": "date"})},
		"timestamp": {"An instant in RFC 3339, unquoted, such as 2026-11-22T10:00:00Z.", text(map[string]any{"format": "date-time"})},
		"size":      {"A size, unquoted, with its unit: B, KB, MB, GB, TB, KiB, MiB, GiB or TiB, such as 512MiB.", text(map[string]any{"pattern": `^\d+(\.\d+)?(B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)$`})},
		"enum":      {"One of the words listed after enum:, unquoted: {enum:AUTO,MANUAL} takes AUTO or MANUAL.", text(nil)},
		"[]string":  {"Quoted texts separated by commas, such as \"a\", \"b\".", list("string")},
		"[]int":     {"Whole numbers separated by commas, unquoted, such as 1, 2.", list("integer")},
		"[]float":   {"Numbers separated by commas, unquoted, such as 0.5, 1.", list("number")},
		"[]bool":    {"true or false separated by commas, unquoted.", list("boolean")},
		blockTable: {"A table under the step, its header first; it says what each column holds, in any order.", map[string]any{
			"type": "array", "items": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		}},
		blockDocString: {"A doc string under the step, between \"\"\" lines, with an optional content type after the opening one.", text(nil)},
	}
}

// customSchema is t as a JSON Schema: the keywords it sets.
func customSchema(t config.Type) map[string]any {
	s := map[string]any{"type": t.Type}
	set := func(key string, v any, ok bool) {
		if ok {
			s[key] = v
		}
	}
	set("enum", t.Enum, len(t.Enum) > 0)
	set("pattern", t.Pattern, t.Pattern != "")
	set("format", t.Format, t.Format != "")
	set("description", t.Description, t.Description != "")
	set("examples", t.Examples, len(t.Examples) > 0)
	for key, v := range map[string]*float64{
		"minimum": t.Minimum, "maximum": t.Maximum, "exclusiveMinimum": t.ExclusiveMinimum, "exclusiveMaximum": t.ExclusiveMaximum,
	} {
		set(key, deref(v), v != nil)
	}
	for key, v := range map[string]*int{"minLength": t.MinLength, "maxLength": t.MaxLength} {
		set(key, deref(v), v != nil)
	}
	return s
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
