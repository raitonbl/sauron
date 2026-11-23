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

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// ParameterType is a placeholder type: how a step writes its value (the literal its
// pattern captures, bare or between quotes as the sentence decides), how the filled text
// converts, the check the converted value must pass, and how the vocabulary describes it.
type ParameterType struct {
	Name        string
	Description string
	// Schema is the JSON Schema of a value of the type.
	Schema map[string]any
	// Builtin is false for a type the configuration defines.
	Builtin bool
	// literal is the regular expression of p's value written bare, of one item for a
	// list; nil for a block, which captures nothing.
	literal func(p expression.Parameter) string
	// list is set for items separated by commas.
	list bool
	// quotable is set for a text type, the only kind a sentence may quote.
	quotable bool
	convert  func(string) (any, error)
	// check refuses a converted value; nil when converting is the whole check.
	check func(any) error
}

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
	if !ok || !pt.Builtin || pt.literal == nil {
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
		literal:     func(expression.Parameter) string { return base.literal(param) },
		quotable:    base.quotable,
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

// A value matches its type's literal or is any run of text holding a dynamic value
// (mixed): an action, between chunks that hold no whitespace, comma, quote or brace.
const (
	action  = `\{\{(?:[^}]|\}[^}])*\}\}`
	chunk   = `[^\s,"{}]*`
	mixed   = `(?:` + chunk + action + `)+` + chunk
	escaped = `(?:[^"\\]|\\.)*`
)

// quotedItem is a quoted value, or one item of a quoted list. mixed comes first, so an
// action holding quotes is not cut at its first one.
const quotedItem = `"(` + mixed + `|` + escaped + `)"`

// pattern is the regular expression of p's value, with one capture group: a quoted
// value without its quotes, a list whole.
func (t ParameterType) pattern(p expression.Parameter) string {
	item := `(?:` + t.literal(p) + `|` + mixed + `)`
	if p.Quoted {
		item = `"(?:` + mixed + `|` + escaped + `)"`
	}
	if t.list {
		return `(` + item + `(?:\s*,\s*` + item + `)*)`
	}
	if p.Quoted {
		return quotedItem
	}
	return `(` + item + `)`
}

// refill is the regular expression a bare value's text must still match once filled,
// the type's literal anchored; nil for a quoted value, which holds any text.
func (t ParameterType) refill(p expression.Parameter) *regexp.Regexp {
	if p.Quoted {
		return nil
	}
	item := `(?:` + t.literal(p) + `)`
	if t.list {
		item += `(?:\s*,\s*` + item + `)*`
	}
	return regexp.MustCompile(`^(?:` + item + `)$`)
}

func fixed(pattern string) func(expression.Parameter) string {
	return func(expression.Parameter) string { return pattern }
}

// bareText is the literal of a bare text: no whitespace and no quote; bareItem, of an
// item of a bare list, holds no comma either.
var (
	bareText = fixed(`[^\s"]+`)
	bareItem = fixed(`[^\s",]+`)
)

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
			Name: "string", Description: "Text. Bare, it holds no whitespace and no quote, such as main; quoted, where the sentence writes \"{string}\", any text, a quote inside written \\\".",
			Schema: text(nil), literal: bareText, quotable: true, convert: textOf,
		},
		{
			Name: "int", Description: "A whole number, always bare, such as 128.", Schema: map[string]any{"type": "integer"},
			literal: fixed(`-?\d+`), convert: intOf,
		},
		{
			Name: "float", Description: "A number, always bare, with an optional fraction, such as 0.75.", Schema: map[string]any{"type": "number"},
			literal: fixed(`-?\d+(?:\.\d+)?`), convert: floatOf,
		},
		{
			Name: "bool", Description: "true or false, always bare.", Schema: map[string]any{"type": "boolean"},
			literal: fixed(`true|false`), convert: boolOf,
		},
		{
			Name: "url", Description: "An absolute URL, such as https://nexus.local; bare or quoted, as the sentence writes it.", Schema: text(map[string]any{"format": "uri"}),
			literal: bareText, quotable: true, convert: urlOf,
		},
		{
			Name: "status", Description: "The status of a workflow or a job, always bare, the same on every service.", Schema: text(nil),
			literal: fixed(`[A-Z_]+`), convert: textOf,
		},
		{
			Name: "glob", Description: "A glob: * matches any run of characters, / included, and ? one character; [, ] and \\ are refused. Bare or quoted, as the sentence writes it.",
			Schema:  text(map[string]any{"pattern": `^[^\[\]\\]*$`}),
			literal: bareText, quotable: true, convert: globOf,
		},
		{
			Name: "regexp", Description: "A regular expression in Go's syntax, which must compile. Bare or quoted, as the sentence writes it.", Schema: text(map[string]any{"format": "regex"}),
			literal: bareText, quotable: true, convert: regexpOf,
		},
		{
			Name: "duration", Description: "A length of time, always bare, in Go's notation, such as 90s or 1h30m.", Schema: text(map[string]any{"format": "duration"}),
			literal: fixed(`(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+`), convert: durationOf,
		},
		{
			Name: "date", Description: "A calendar date, always bare, such as 2026-11-22.", Schema: text(map[string]any{"format": "date"}),
			literal: fixed(`\d{4}-\d{2}-\d{2}`), convert: dateOf,
		},
		{
			Name: "timestamp", Description: "An instant in RFC 3339, always bare, such as 2026-11-22T10:00:00Z.", Schema: text(map[string]any{"format": "date-time"}),
			literal: fixed(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`), convert: timestampOf,
		},
		{
			Name: "size", Description: "A size, always bare, with its unit: B, KB, MB, GB, TB, KiB, MiB, GiB or TiB, such as 512MiB.",
			Schema:  text(map[string]any{"pattern": `^\d+(\.\d+)?(B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)$`}),
			literal: fixed(`\d+(?:\.\d+)?(?:B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)`), convert: sizeOf,
		},
		{
			Name: "enum", Description: "One of the words listed after enum:, always bare: {enum:AUTO,MANUAL} takes AUTO or MANUAL.", Schema: text(nil),
			literal: choices, convert: textOf,
		},
		{
			Name: "[]string", Description: "Texts separated by commas: bare, such as a, b, each with no whitespace, quote or comma; or quoted, where the sentence writes \"{[]string}\", each item between its own quotes, such as \"a\", \"b\".", Schema: list("string"),
			literal: bareItem, list: true, quotable: true, convert: listOf[string](textOf),
		},
		{
			Name: "[]int", Description: "Whole numbers separated by commas, always bare, such as 1, 2.", Schema: list("integer"),
			literal: fixed(`-?\d+`), list: true, convert: listOf[int64](intOf),
		},
		{
			Name: "[]float", Description: "Numbers separated by commas, always bare, such as 0.5, 1.", Schema: list("number"),
			literal: fixed(`-?\d+(?:\.\d+)?`), list: true, convert: listOf[float64](floatOf),
		},
		{
			Name: "[]bool", Description: "true or false separated by commas, always bare.", Schema: list("boolean"),
			literal: fixed(`true|false`), list: true, convert: listOf[bool](boolOf),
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

// choices is the literal of an enum: one of its words.
func choices(p expression.Parameter) string {
	words := make([]string, len(p.Choices))
	for i, w := range p.Choices {
		words[i] = regexp.QuoteMeta(w)
	}
	return strings.Join(words, "|")
}

// value converts raw, the text t captured for p, and checks it. With a fill, it fills
// the dynamic values first; a bare value that held one must still match refill, the
// literal of its type, before it converts. A nil fill leaves them as written.
func (t ParameterType) value(p expression.Parameter, raw string, fill filler, refill *regexp.Regexp) (any, error) {
	texts := t.fillable(p, raw)
	if fill != nil {
		for i, s := range texts {
			var err error
			if texts[i], err = fill(s); err != nil {
				return nil, fmt.Errorf("{%s} %q: %w", p.Name, raw, err)
			}
		}
	}
	if t.list && p.Quoted {
		return texts, nil
	}
	text := texts[0]
	if fill != nil && refill != nil && strings.Contains(raw, "{{") && !refill.MatchString(text) {
		return nil, fmt.Errorf("{%s} %q: filled as %q: not %s", p.Name, raw, text, t.kind(p))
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

// fillable are the texts of raw whose dynamic values are filled: each item of a quoted
// list, else the value, a quoted one without its escapes, as Cucumber's {string} does.
func (t ParameterType) fillable(p expression.Parameter, raw string) []string {
	switch {
	case t.list && p.Quoted:
		var out []string
		for _, m := range quotedItems.FindAllStringSubmatch(raw, -1) {
			out = append(out, unescape(m[1]))
		}
		return out
	case p.Quoted:
		return []string{unescape(raw)}
	default:
		return []string{raw}
	}
}

// templates parses the dynamic values of raw, refusing those that would fail to fill
// whatever the State holds.
func (t ParameterType) templates(p expression.Parameter, raw string) error {
	for _, s := range t.fillable(p, raw) {
		if !strings.Contains(s, "{{") {
			continue
		}
		if _, err := templateOf(s); err != nil {
			return fmt.Errorf("{%s} %q: %w", p.Name, raw, err)
		}
	}
	return nil
}

// kind names what a filled text failed to be: one of an enum's words, or a value of t.
func (t ParameterType) kind(p expression.Parameter) string {
	if len(p.Choices) > 0 {
		return "one of " + strings.Join(p.Choices, ", ")
	}
	if strings.ContainsRune("aeiou", rune(t.Name[0])) {
		return "an " + t.Name
	}
	return "a " + t.Name
}

func textOf(s string) (any, error) { return s, nil }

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

func sizeOf(s string) (any, error) {
	v, err := step.ParseSize(s)
	return v, err //nolint:wrapcheck // value names the value
}

var quotedItems = regexp.MustCompile(quotedItem)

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
