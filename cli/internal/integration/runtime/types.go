package runtime

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// ParameterType is a placeholder type: how a step writes its value (the pattern that
// captures it and where it may hold a dynamic value), how the filled text converts, the
// check the converted value must pass, and how the vocabulary describes it.
type ParameterType struct {
	Name        string
	Description string
	// Schema is the JSON Schema of a value of the type.
	Schema map[string]any
	// Builtin is false for a type the configuration defines.
	Builtin bool
	// pattern is the regular expression of p, with one capture group; nil for a block,
	// which captures nothing.
	pattern func(p expression.Parameter) string
	fill    fillMode
	// convert turns the filled text into the value; nil for fillItems.
	convert func(string) (any, error)
	// check refuses a converted value; nil when converting is the whole check.
	check func(any) error
}

// fillMode is where a parameter's value may hold a dynamic value.
type fillMode int

const (
	// fillNone: never, as for a status, a boolean or a choice.
	fillNone fillMode = iota
	// fillQuoted: inside the quotes, filled once the quotes' escapes are removed.
	fillQuoted
	// fillBare: the value, written bare in place of an unquoted one.
	fillBare
	// fillItems: inside each quoted item of a list.
	fillItems
)

// Types are the placeholder types a declaration may use: the built-in ones and those
// the configuration defines.
type Types struct {
	byName map[string]ParameterType
}

// TypesOption changes a built-in type of the Types NewTypes returns.
type TypesOption func(map[string]ParameterType)

// WithCheck has the built-in type name refuse the converted values check refuses, and
// adds keywords to its schema, for a type whose values only the caller knows.
func WithCheck(name string, check func(any) error, keywords map[string]any) TypesOption {
	return func(types map[string]ParameterType) {
		t := types[name]
		t.check = check
		maps.Copy(t.Schema, keywords)
		types[name] = t
	}
}

// NewTypes returns the built-in types, changed by opts, and each type of custom, which
// is written, filled and converted as its base built-in type and checked by its
// Checker.
func NewTypes(custom map[string]config.Type, opts ...TypesOption) (Types, error) {
	byName := map[string]ParameterType{}
	for _, t := range builtins() {
		t.Builtin = true
		byName[t.Name] = t
	}
	for _, opt := range opts {
		opt(byName)
	}
	for _, name := range slices.Sorted(maps.Keys(custom)) {
		t, err := customType(name, custom[name], byName)
		if err != nil {
			return Types{}, err
		}
		byName[name] = t
	}
	return Types{byName: byName}, nil
}

// All are every type, by name.
func (t Types) All() []ParameterType {
	out := make([]ParameterType, 0, len(t.byName))
	for _, name := range slices.Sorted(maps.Keys(t.byName)) {
		out = append(out, t.byName[name])
	}
	return out
}

// lookup is the type of p: a built-in type that captures a value, or, for a custom
// placeholder, the configuration's type of that name.
func (t Types) lookup(p expression.Parameter) (ParameterType, error) {
	if p.Type == expression.Custom {
		pt, ok := t.byName[p.Name]
		if !ok || pt.Builtin {
			return ParameterType{}, fmt.Errorf("{%s} is not a type the configuration defines", p.Name)
		}
		return pt, nil
	}
	pt, ok := t.byName[p.Type]
	if !ok || !pt.Builtin || pt.pattern == nil {
		return ParameterType{}, fmt.Errorf("{%s} has no capture", p.Name)
	}
	return pt, nil
}

// bases are the built-in types each JSON Schema type of a custom type is written and
// delivered as.
var bases = map[string]string{
	config.TypeString: "string", config.TypeInteger: "int", config.TypeNumber: "float", config.TypeBoolean: "bool",
}

// customType decorates t's base built-in type: a string with an enum is written as an
// {enum:…} of its values, any other type as its built-in placeholder.
func customType(name string, t config.Type, builtins map[string]ParameterType) (ParameterType, error) {
	baseName, ok := bases[t.Type]
	if !ok {
		return ParameterType{}, fmt.Errorf("runtime: type %q: %q is not string, integer, number or boolean", name, t.Type)
	}
	param := expression.Parameter{Name: baseName, Type: baseName}
	if t.Type == config.TypeString && len(t.Enum) > 0 {
		param = expression.Parameter{Type: "enum"}
		for _, e := range t.Enum {
			param.Choices = append(param.Choices, fmt.Sprint(e))
		}
		param.Name = "enum:" + strings.Join(param.Choices, ",")
	}
	base := builtins[param.Type]
	return ParameterType{
		Name:        name,
		Description: t.Description,
		Schema:      customSchema(t),
		pattern:     func(expression.Parameter) string { return base.pattern(param) },
		fill:        base.fill,
		convert:     base.convert,
		check:       t.Checker(),
	}, nil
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

const quoted = `(?:[^"\\]|\\.)*`

// placeholder is a dynamic value written bare, in place of an unquoted value.
const placeholder = `\{\{.+?\}\}`

func fixed(pattern string) func(expression.Parameter) string {
	return func(expression.Parameter) string { return pattern }
}

// bare is the capture group of an unquoted value that may also be a bare dynamic value.
func bare(value string) func(expression.Parameter) string {
	return fixed(`(` + value + `|` + placeholder + `)`)
}

var quotedValue = fixed(`"(` + quoted + `)"`)

func text(extra map[string]any) map[string]any {
	s := map[string]any{"type": "string"}
	maps.Copy(s, extra)
	return s
}

func list(item string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": item}}
}

// builtins are every parameter type of expression.Names and the two blocks, each
// built anew, so no caller shares a schema.
func builtins() []ParameterType {
	return []ParameterType{
		{
			Name: "string", Description: "Quoted text, such as \"main\"; a quote inside is written \\\".", Schema: text(nil),
			pattern: quotedValue, fill: fillQuoted, convert: word,
		},
		{
			Name: "int", Description: "A whole number, unquoted, such as 128.", Schema: map[string]any{"type": "integer"},
			pattern: bare(`-?\d+`), fill: fillBare, convert: intOf,
		},
		{
			Name: "float", Description: "A number, unquoted, with an optional fraction, such as 0.75.", Schema: map[string]any{"type": "number"},
			pattern: bare(`-?\d+(?:\.\d+)?`), fill: fillBare, convert: floatOf,
		},
		{
			Name: "bool", Description: "true or false, unquoted.", Schema: map[string]any{"type": "boolean"},
			pattern: fixed(`(true|false)`), fill: fillNone, convert: boolOf,
		},
		{
			Name: "url", Description: "A quoted absolute URL, such as \"https://nexus.local\".", Schema: text(map[string]any{"format": "uri"}),
			pattern: quotedValue, fill: fillQuoted, convert: urlOf,
		},
		{
			Name: "status", Description: "The status of a workflow or a job, unquoted, the same on every service.", Schema: text(nil),
			pattern: fixed(`([A-Z_]+)`), fill: fillNone, convert: word,
		},
		{
			Name: "glob", Description: "A quoted glob: * matches any run of characters, / included, and ? one character; [, ] and \\ are refused.",
			Schema:  text(map[string]any{"pattern": `^[^\[\]\\]*$`}),
			pattern: quotedValue, fill: fillQuoted, convert: globOf,
		},
		{
			Name: "regexp", Description: "A quoted regular expression in Go's syntax, which must compile.", Schema: text(map[string]any{"format": "regex"}),
			pattern: quotedValue, fill: fillQuoted, convert: regexpOf,
		},
		{
			Name: "duration", Description: "A length of time, unquoted, in Go's notation, such as 90s or 1h30m.", Schema: text(map[string]any{"format": "duration"}),
			pattern: bare(`(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+`), fill: fillBare, convert: durationOf,
		},
		{
			Name: "date", Description: "A calendar date, unquoted, such as 2026-11-22.", Schema: text(map[string]any{"format": "date"}),
			pattern: bare(`\d{4}-\d{2}-\d{2}`), fill: fillBare, convert: dateOf,
		},
		{
			Name: "timestamp", Description: "An instant in RFC 3339, unquoted, such as 2026-11-22T10:00:00Z.", Schema: text(map[string]any{"format": "date-time"}),
			pattern: bare(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`), fill: fillBare, convert: timestampOf,
		},
		{
			Name: "size", Description: "A size, unquoted, with its unit: B, KB, MB, GB, TB, KiB, MiB, GiB or TiB, such as 512MiB.",
			Schema:  text(map[string]any{"pattern": `^\d+(\.\d+)?(B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)$`}),
			pattern: bare(`\d+(?:\.\d+)?(?:B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)`), fill: fillBare, convert: sizeOf,
		},
		{
			Name: "enum", Description: "One of the words listed after enum:, unquoted: {enum:AUTO,MANUAL} takes AUTO or MANUAL.", Schema: text(nil),
			pattern: choices, fill: fillNone, convert: word,
		},
		{
			Name: "[]string", Description: "Quoted texts separated by commas, such as \"a\", \"b\".", Schema: list("string"),
			pattern: fixed(`("` + quoted + `"(?:\s*,\s*"` + quoted + `")*)`), fill: fillItems,
		},
		{
			Name: "[]int", Description: "Whole numbers separated by commas, unquoted, such as 1, 2.", Schema: list("integer"),
			pattern: bare(`-?\d+(?:\s*,\s*-?\d+)*`), fill: fillBare, convert: listOf[int64](intOf),
		},
		{
			Name: "[]float", Description: "Numbers separated by commas, unquoted, such as 0.5, 1.", Schema: list("number"),
			pattern: bare(`-?\d+(?:\.\d+)?(?:\s*,\s*-?\d+(?:\.\d+)?)*`), fill: fillBare, convert: listOf[float64](floatOf),
		},
		{
			Name: "[]bool", Description: "true or false separated by commas, unquoted.", Schema: list("boolean"),
			pattern: fixed(`((?:true|false)(?:\s*,\s*(?:true|false))*)`), fill: fillNone, convert: listOf[bool](boolOf),
		},
		{
			Name: "table", Description: "A table under the step, its header first; it says what each column holds, in any order.",
			Schema: map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}},
		},
		{
			Name: "docstring", Description: "A doc string under the step, between \"\"\" lines, with an optional content type after the opening one.",
			Schema: text(nil),
		},
	}
}

// choices is the capture group of an enum: one of its words.
func choices(p expression.Parameter) string {
	words := make([]string, len(p.Choices))
	for i, w := range p.Choices {
		words[i] = regexp.QuoteMeta(w)
	}
	return "(" + strings.Join(words, "|") + ")"
}

// value converts raw, the text t captured for p, filling its dynamic values with fill
// first, and checks it; a nil fill leaves them as written.
func (t ParameterType) value(p expression.Parameter, raw string, fill filler) (any, error) {
	if fill == nil {
		fill = func(s string) (string, error) { return s, nil }
	}
	text := raw
	var err error
	switch t.fill {
	case fillQuoted:
		text, err = fill(unescape(raw))
	case fillBare:
		text, err = fill(raw)
	case fillItems:
		var items []string
		if items, err = itemsOf(raw, fill); err == nil {
			return items, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("{%s} %q: %w", p.Name, raw, err)
	}
	v, err := t.convert(text)
	if err == nil && t.check != nil {
		err = t.check(v)
	}
	if err != nil {
		return nil, fmt.Errorf("{%s} %q: %w", p.Name, raw, err)
	}
	return v, nil
}

func word(s string) (any, error) { return s, nil }

// unescape removes the escapes of a quoted value's double quotes, as Cucumber's
// {string} does.
func unescape(s string) string { return strings.ReplaceAll(s, `\"`, `"`) }

func regexpOf(s string) (any, error) {
	re, err := regexp.Compile(s)
	if err != nil {
		return nil, err //nolint:wrapcheck // value names the value
	}
	return re, nil
}

func globOf(s string) (any, error) {
	g, err := step.ParseGlob(s)
	if err != nil {
		return nil, err
	}
	return g, nil
}

func urlOf(s string) (any, error) {
	u, err := url.Parse(s)
	if err != nil {
		return nil, err //nolint:wrapcheck // value names the value
	}
	if !u.IsAbs() || u.Host == "" {
		return nil, errors.New("not an absolute URL")
	}
	return s, nil
}

func intOf(s string) (any, error) {
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err //nolint:wrapcheck // value names the value
}

func floatOf(s string) (any, error) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err //nolint:wrapcheck // value names the value
}

func boolOf(s string) (any, error) {
	v, err := strconv.ParseBool(s)
	return v, err //nolint:wrapcheck // value names the value
}

func durationOf(s string) (any, error) {
	v, err := time.ParseDuration(s)
	return v, err //nolint:wrapcheck // value names the value
}

func dateOf(s string) (any, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, err //nolint:wrapcheck // value names the value
	}
	return step.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
}

func timestampOf(s string) (any, error) {
	v, err := time.Parse(time.RFC3339Nano, s)
	return v, err //nolint:wrapcheck // value names the value
}

var units = []struct {
	suffix string
	bytes  float64
}{
	{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40},
	{"KB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"TB", 1e12}, {"B", 1},
}

func sizeOf(s string) (any, error) {
	for _, u := range units {
		if n, ok := strings.CutSuffix(s, u.suffix); ok {
			f, err := strconv.ParseFloat(n, 64)
			if err != nil {
				return nil, err //nolint:wrapcheck // value names the value
			}
			return step.Size(f * u.bytes), nil
		}
	}
	return nil, errors.New("no unit")
}

var quotedItem = regexp.MustCompile(`"(` + quoted + `)"`)

// itemsOf returns the items of a quoted list, each filled.
func itemsOf(s string, fill filler) ([]string, error) {
	var out []string
	for _, m := range quotedItem.FindAllStringSubmatch(s, -1) {
		v, err := fill(unescape(m[1]))
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

var comma = regexp.MustCompile(`\s*,\s*`)

// listOf converts a comma-separated list with convert, into a slice of what it returns.
func listOf[T any](convert func(string) (any, error)) func(string) (any, error) {
	return func(s string) (any, error) {
		var out []T
		for _, item := range comma.Split(s, -1) {
			v, err := convert(item)
			if err != nil {
				return nil, err
			}
			out = append(out, v.(T))
		}
		return out, nil
	}
}
