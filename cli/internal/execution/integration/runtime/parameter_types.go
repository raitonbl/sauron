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

	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type ParameterType struct {
	Name        string
	Description string
	Schema      map[string]any
	// Values as a step writes them.
	Examples []string
	Builtin  bool
	// nil for a block, which captures nothing.
	literalPattern func(p expression.Parameter) string
	list           bool
	quotable       bool
	convert        func(string) (any, error)
	check          func(any) error
}

type ParameterTypes struct {
	byName map[string]ParameterType
}

type ParameterTypesOption func(map[string]ParameterType)

func WithCheck(name string, check func(any) error, schemaKeywords map[string]any) ParameterTypesOption {
	return func(types map[string]ParameterType) {
		t := types[name]
		t.check = check
		maps.Copy(t.Schema, schemaKeywords)
		types[name] = t
	}
}

func NewParameterTypes(custom map[string]config.Type, opts ...ParameterTypesOption) (ParameterTypes, error) {
	byName := map[string]ParameterType{}
	for _, t := range builtins() {
		t.Builtin = true
		byName[t.Name] = t
	}
	for _, opt := range opts {
		opt(byName)
	}
	return ParameterTypes{byName: byName}.With(custom)
}

// A copy of t with custom over its own custom types: a project's types over the configuration's (ADR-0019).
func (t ParameterTypes) With(custom map[string]config.Type) (ParameterTypes, error) {
	byName := maps.Clone(t.byName)
	for _, name := range slices.Sorted(maps.Keys(custom)) {
		if byName[name].Builtin {
			return ParameterTypes{}, fmt.Errorf("runtime: type %q: {%s} is a built-in placeholder", name, name)
		}
		ct, err := customType(name, custom[name], byName)
		if err != nil {
			return ParameterTypes{}, err
		}
		byName[name] = ct
	}
	return ParameterTypes{byName: byName}, nil
}

func (t ParameterTypes) All() []ParameterType {
	out := make([]ParameterType, 0, len(t.byName))
	for _, name := range slices.Sorted(maps.Keys(t.byName)) {
		out = append(out, t.byName[name])
	}
	return out
}

func (t ParameterTypes) lookup(p expression.Parameter) (ParameterType, error) {
	if p.Type == expression.Custom {
		pt, ok := t.byName[p.Name]
		switch {
		case !ok:
			return ParameterType{}, fmt.Errorf("{%s}%w", p.Name, ErrUndefinedType)
		case pt.Builtin:
			return ParameterType{}, fmt.Errorf("{%s} is a built-in placeholder", p.Name)
		}
		return pt, nil
	}
	pt, ok := t.byName[p.Type]
	if !ok || !pt.Builtin || pt.literalPattern == nil {
		return ParameterType{}, fmt.Errorf("{%s} has no capture", p.Name)
	}
	return pt, nil
}

// Its text follows the placeholder: "{environment} is a type ...".
var ErrUndefinedType = errors.New(" is a type neither the project nor the configuration defines")

var builtinNameByConfigType = map[string]string{
	config.TypeString: "string", config.TypeInteger: "int", config.TypeNumber: "float", config.TypeBoolean: "bool",
}

// Read only: CheckValue takes a type's literal and converter from it.
var builtinByName = func() map[string]ParameterType {
	out := map[string]ParameterType{}
	for _, t := range builtins() {
		out[t.Name] = t
	}
	return out
}()

// A value matches its type's literal or is any run of text holding a dynamic value
// (mixedPattern): an action, between chunks that hold no whitespace, comma, quote or brace.
const (
	actionPattern  = `\{\{(?:[^}]|\}[^}])*\}\}`
	chunkPattern   = `[^\s,"{}]*`
	mixedPattern   = `(?:` + chunkPattern + actionPattern + `)+` + chunkPattern
	escapedPattern = `(?:[^"\\]|\\.)*`
)

// A quoted item tries mixedPattern first, so an action holding quotes is not cut at its first one.
const quotedItem = `"(` + mixedPattern + `|` + escapedPattern + `)"`

// One capture group: a quoted value without its quotes, a list whole.
func (t ParameterType) capturePattern(p expression.Parameter) string {
	item := `(?:` + t.literalPattern(p) + `|` + mixedPattern + `)`
	if p.Quoted {
		item = `"(?:` + mixedPattern + `|` + escapedPattern + `)"`
	}
	if t.list {
		return `(` + item + `(?:\s*,\s*` + item + `)*)`
	}
	if p.Quoted {
		return quotedItem
	}
	return `(` + item + `)`
}

func (t ParameterType) literalMatcher(p expression.Parameter) *regexp.Regexp {
	if p.Quoted {
		return nil
	}
	item := `(?:` + t.literalPattern(p) + `)`
	if t.list {
		item += `(?:\s*,\s*` + item + `)*`
	}
	return regexp.MustCompile(`^(?:` + item + `)$`)
}

var (
	bareText = fixedLiteral(`[^\s"]+`)
	bareItem = fixedLiteral(`[^\s",]+`)
)

// With a fill, the dynamic values are filled first; a bare value that held one must
// still match its literalMatcher before it converts. A nil fill leaves them as written.
func (t ParameterType) value(p expression.Parameter, raw string, fill filler, refill *regexp.Regexp) (any, error) {
	texts := t.fillableTexts(p, raw)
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
		return nil, fmt.Errorf("{%s} %q: filled as %q: not %s", p.Name, raw, text, t.expectedText(p))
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

func (t ParameterType) fillableTexts(p expression.Parameter, raw string) []string {
	switch {
	case t.list && p.Quoted:
		var out []string
		for _, m := range quotedItems.FindAllStringSubmatch(raw, -1) {
			out = append(out, t.unescape(m[1]))
		}
		return out
	case p.Quoted:
		return []string{t.unescape(raw)}
	default:
		return []string{raw}
	}
}

// Refuses the dynamic values that would fail to fill whatever the State holds.
func (t ParameterType) checkTemplates(p expression.Parameter, raw string) error {
	for _, s := range t.fillableTexts(p, raw) {
		if !strings.Contains(s, "{{") {
			continue
		}
		if _, err := templateOf(s); err != nil {
			return fmt.Errorf("{%s} %q: %w", p.Name, raw, err)
		}
	}
	return nil
}

func (t ParameterType) expectedText(p expression.Parameter) string {
	if len(p.Choices) > 0 {
		return "one of " + strings.Join(p.Choices, ", ")
	}
	if strings.ContainsRune("aeiou", rune(t.Name[0])) {
		return "an " + t.Name
	}
	return "a " + t.Name
}

func (t ParameterType) unescape(s string) string { return strings.ReplaceAll(s, `\"`, `"`) }

// Decorates t's base built-in type: a string with an enum is written as an {enum:…} of its
// values, any other type as its built-in placeholder.
func customType(name string, t config.Type, builtins map[string]ParameterType) (ParameterType, error) {
	baseName, ok := builtinNameByConfigType[t.Type]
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
	check := t.Checker()
	// The configuration's examples, else its enum: a base example may break its constraints.
	examples := t.Examples
	if len(examples) == 0 {
		examples = t.Enum
	}
	return ParameterType{
		Name:           name,
		Description:    t.Description,
		Schema:         customSchema(t),
		Examples:       textsOf(examples),
		literalPattern: func(expression.Parameter) string { return base.literalPattern(param) },
		quotable:       base.quotable,
		convert:        func(s string) (any, error) { return checkedValue(base.convert, check, s) },
	}, nil
}

// Checks text as a custom type's value is checked: the reason it is not one of t's values, or nil. Any text is a
// string; any other type takes its built-in type's literal, so "1" is not a boolean.
func CheckValue(t config.Type, text string) error {
	name, ok := builtinNameByConfigType[t.Type]
	if !ok {
		return fmt.Errorf("runtime: %q is not string, integer, number or boolean", t.Type)
	}
	base, check := builtinByName[name], t.Checker()
	if t.Type != config.TypeString && !base.literalMatcher(expression.Parameter{}).MatchString(text) {
		return check(text)
	}
	_, err := checkedValue(base.convert, check, text)
	return err
}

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

func textsOf(values []any) []string {
	out := make([]string, 0, len(values)) // [], not null, in the document
	for _, v := range values {
		out = append(out, config.ValueText(v))
	}
	return out
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// A text its type cannot read is reported as the check reports a value of another type: "not an integer".
func checkedValue(convert func(string) (any, error), check func(any) error, text string) (any, error) {
	v, err := convert(text)
	if err != nil {
		return nil, check(text)
	}
	if err := check(v); err != nil {
		return nil, err
	}
	return v, nil
}

func fixedLiteral(pattern string) func(expression.Parameter) string {
	return func(expression.Parameter) string { return pattern }
}

func stringSchema(extra map[string]any) map[string]any {
	s := map[string]any{"type": "string"}
	maps.Copy(s, extra)
	return s
}

func arraySchema(item string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": item}}
}

// Each is built anew, so no caller shares a schema.
func builtins() []ParameterType {
	return []ParameterType{
		{
			Name: "string", Examples: []string{"main", `"integration-tests"`}, Description: "Text. Bare, it holds no whitespace and no quote, such as main; quoted, where the sentence writes \"{string}\", any text, a quote inside written \\\".",
			Schema: stringSchema(nil), literalPattern: bareText, quotable: true, convert: textOf,
		},
		{
			Name: "int", Examples: []string{"8", "128"}, Description: "A whole number, always bare, such as 128.", Schema: map[string]any{"type": "integer"},
			literalPattern: fixedLiteral(`-?\d+`), convert: intOf,
		},
		{
			Name: "float", Examples: []string{"0.75", "2"}, Description: "A number, always bare, with an optional fraction, such as 0.75.", Schema: map[string]any{"type": "number"},
			literalPattern: fixedLiteral(`-?\d+(?:\.\d+)?`), convert: floatOf,
		},
		{
			Name: "bool", Examples: []string{"true", "false"}, Description: "true or false, always bare.", Schema: map[string]any{"type": "boolean"},
			literalPattern: fixedLiteral(`true|false`), convert: boolOf,
		},
		{
			Name: "url", Examples: []string{"https://nexus.local"}, Description: "An absolute URL, such as https://nexus.local; bare or quoted, as the sentence writes it.", Schema: stringSchema(map[string]any{"format": "uri"}),
			literalPattern: bareText, quotable: true, convert: urlOf,
		},
		{
			Name: "status", Examples: []string{"SUCCEEDED", "FAILED"}, Description: "The status of a workflow or a job, always bare, the same on every service.", Schema: stringSchema(nil),
			literalPattern: fixedLiteral(`[A-Z_]+`), convert: textOf,
		},
		{
			Name: "glob", Examples: []string{"dist/*.tar.gz"}, Description: "A glob: * matches any run of characters, / included, and ? one character; [, ] and \\ are refused. Bare or quoted, as the sentence writes it.",
			Schema:         stringSchema(map[string]any{"pattern": `^[^\[\]\\]*$`}),
			literalPattern: bareText, quotable: true, convert: globOf,
		},
		{
			Name: "regexp", Examples: []string{"^v[0-9]+$"}, Description: "A regular expression in Go's syntax, which must compile. Bare or quoted, as the sentence writes it.", Schema: stringSchema(map[string]any{"format": "regex"}),
			literalPattern: bareText, quotable: true, convert: regexpOf,
		},
		{
			Name: "duration", Examples: []string{"90s", "1h30m"}, Description: "A length of time, always bare, in Go's notation, such as 90s or 1h30m.", Schema: stringSchema(map[string]any{"format": "duration"}),
			literalPattern: fixedLiteral(`(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+`), convert: durationOf,
		},
		{
			Name: "date", Examples: []string{"2026-11-22"}, Description: "A calendar date, always bare, such as 2026-11-22.", Schema: stringSchema(map[string]any{"format": "date"}),
			literalPattern: fixedLiteral(`\d{4}-\d{2}-\d{2}`), convert: dateOf,
		},
		{
			Name: "timestamp", Examples: []string{"2026-11-22T10:00:00Z"}, Description: "An instant in RFC 3339, always bare, such as 2026-11-22T10:00:00Z.", Schema: stringSchema(map[string]any{"format": "date-time"}),
			literalPattern: fixedLiteral(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`), convert: timestampOf,
		},
		{
			Name: "size", Examples: []string{"512MiB", "1.5GB"}, Description: "A size, always bare, with its unit: B, KB, MB, GB, TB, KiB, MiB, GiB or TiB, such as 512MiB.",
			Schema:         stringSchema(map[string]any{"pattern": `^\d+(\.\d+)?(B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)$`}),
			literalPattern: fixedLiteral(`\d+(?:\.\d+)?(?:B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)`), convert: sizeOf,
		},
		{
			Name: "enum", Examples: []string{"AUTO", "MANUAL"}, Description: "One of the words listed after enum:, always bare: {enum:AUTO,MANUAL} takes AUTO or MANUAL.", Schema: stringSchema(nil),
			literalPattern: choices, convert: textOf,
		},
		{
			Name: "[]string", Examples: []string{"a, b", `"a", "b"`}, Description: "Texts separated by commas: bare, such as a, b, each with no whitespace, quote or comma; or quoted, where the sentence writes \"{[]string}\", each item between its own quotes, such as \"a\", \"b\".", Schema: arraySchema("string"),
			literalPattern: bareItem, list: true, quotable: true, convert: listOf[string](textOf),
		},
		{
			Name: "[]int", Examples: []string{"1, 2"}, Description: "Whole numbers separated by commas, always bare, such as 1, 2.", Schema: arraySchema("integer"),
			literalPattern: fixedLiteral(`-?\d+`), list: true, convert: listOf[int64](intOf),
		},
		{
			Name: "[]float", Examples: []string{"0.5, 1"}, Description: "Numbers separated by commas, always bare, such as 0.5, 1.", Schema: arraySchema("number"),
			literalPattern: fixedLiteral(`-?\d+(?:\.\d+)?`), list: true, convert: listOf[float64](floatOf),
		},
		{
			Name: "[]bool", Examples: []string{"true, false"}, Description: "true or false separated by commas, always bare.", Schema: arraySchema("boolean"),
			literalPattern: fixedLiteral(`true|false`), list: true, convert: listOf[bool](boolOf),
		},
		{
			Name: "table", Examples: []string{"| name | status |"}, Description: "A table under the step, its header first; it says what each column holds, in any order.",
			Schema: map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}},
		},
		{
			Name: "docstring", Examples: []string{`"""json`}, Description: "A doc string under the step, between \"\"\" lines, with an optional content type after the opening one.",
			Schema: stringSchema(nil),
		},
	}
}

func choices(p expression.Parameter) string {
	words := make([]string, len(p.Choices))
	for i, w := range p.Choices {
		words[i] = regexp.QuoteMeta(w)
	}
	return strings.Join(words, "|")
}

func textOf(s string) (any, error) { return s, nil }

var (
	regexpOf    = asConverter(regexp.Compile)
	globOf      = asConverter(step.ParseGlob)
	intOf       = asConverter(func(s string) (int64, error) { return strconv.ParseInt(s, 10, 64) })
	floatOf     = asConverter(func(s string) (float64, error) { return strconv.ParseFloat(s, 64) })
	boolOf      = asConverter(strconv.ParseBool)
	durationOf  = asConverter(time.ParseDuration)
	timestampOf = asConverter(func(s string) (time.Time, error) { return time.Parse(time.RFC3339Nano, s) })
	sizeOf      = asConverter(step.ParseSize)
)

// No value when parse fails, rather than T's zero.
func asConverter[T any](parse func(string) (T, error)) func(string) (any, error) {
	return func(s string) (any, error) {
		v, err := parse(s)
		if err != nil {
			return nil, err
		}
		return v, nil
	}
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

func dateOf(s string) (any, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, err //nolint:wrapcheck // value names the value
	}
	return step.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
}

var quotedItems = regexp.MustCompile(quotedItem)

var comma = regexp.MustCompile(`\s*,\s*`)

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
