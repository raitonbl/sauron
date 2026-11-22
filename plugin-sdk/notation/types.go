package notation

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/delfimarime/hecate/plugin-sdk/pattern"
)

// Type is a scalar or list placeholder.
type Type struct {
	Name    string
	pattern string // its regular expression, with one capture group
	goType  reflect.Type
	fill    fillMode
	convert func(string) (any, error)
}

// fillMode is where a placeholder's value may hold a dynamic value.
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

// filler fills the dynamic values of a text.
type filler func(string) (string, error)

// GoType is the type of the values Convert returns.
func (t Type) GoType() reflect.Type { return t.goType }

// Convert turns the text the placeholder captured into its value.
func (t Type) Convert(text string) (any, error) {
	return t.convertFilled(text, nil)
}

// convertFilled is Convert, filling the dynamic values of the text with fill first; a
// nil fill leaves them as written.
func (t Type) convertFilled(raw string, fill filler) (any, error) {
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
		return nil, fmt.Errorf("{%s} %q: %w", t.Name, raw, err)
	}
	v, err := t.convert(text)
	if err != nil {
		return nil, fmt.Errorf("{%s} %q: %w", t.Name, raw, err)
	}
	return v, nil
}

// Date is a calendar date, with no time of day or zone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

// Size is a number of bytes.
type Size int64

// Table is a data table: its first row names the columns.
type Table struct {
	Header []string
	Rows   [][]string
}

// DocString is a doc string and its media type, empty when the step names none.
type DocString struct {
	Content   string
	MediaType string
}

const quoted = `(?:[^"\\]|\\.)*`

var (
	typeOfString    = reflect.TypeFor[string]()
	typeOfInt       = reflect.TypeFor[int64]()
	typeOfFloat     = reflect.TypeFor[float64]()
	typeOfBool      = reflect.TypeFor[bool]()
	typeOfDuration  = reflect.TypeFor[time.Duration]()
	typeOfTime      = reflect.TypeFor[time.Time]()
	typeOfDate      = reflect.TypeFor[Date]()
	typeOfSize      = reflect.TypeFor[Size]()
	typeOfTable     = reflect.TypeFor[Table]()
	typeOfDocString = reflect.TypeFor[DocString]()
)

// template is a dynamic value written bare, in place of an unquoted value.
const template = `\{\{.+?\}\}`

// bare is the capture group of an unquoted value that may also be a bare dynamic value.
func bare(value string) string { return `(` + value + `|` + template + `)` }

var types = map[string]Type{
	"string":    {pattern: `"(` + quoted + `)"`, goType: typeOfString, fill: fillQuoted, convert: word},
	"regexp":    {pattern: `"(` + quoted + `)"`, goType: typeOfString, fill: fillQuoted, convert: regexpOf},
	"glob":      {pattern: `"(` + quoted + `)"`, goType: typeOfString, fill: fillQuoted, convert: globOf},
	"url":       {pattern: `"(` + quoted + `)"`, goType: typeOfString, fill: fillQuoted, convert: urlOf},
	"status":    {pattern: `([A-Z_]+)`, goType: typeOfString, fill: fillNone, convert: word},
	"int":       {pattern: bare(`-?\d+`), goType: typeOfInt, fill: fillBare, convert: intOf},
	"float":     {pattern: bare(`-?\d+(?:\.\d+)?`), goType: typeOfFloat, fill: fillBare, convert: floatOf},
	"bool":      {pattern: `(true|false)`, goType: typeOfBool, fill: fillNone, convert: boolOf},
	"duration":  {pattern: bare(`(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+`), goType: typeOfDuration, fill: fillBare, convert: durationOf},
	"date":      {pattern: bare(`\d{4}-\d{2}-\d{2}`), goType: typeOfDate, fill: fillBare, convert: dateOf},
	"timestamp": {pattern: bare(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`), goType: typeOfTime, fill: fillBare, convert: timestampOf},
	"size":      {pattern: bare(`\d+(?:\.\d+)?(?:B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)`), goType: typeOfSize, fill: fillBare, convert: sizeOf},
	"[]string":  {pattern: `("` + quoted + `"(?:\s*,\s*"` + quoted + `")*)`, goType: reflect.TypeFor[[]string](), fill: fillItems},
	"[]int":     {pattern: bare(`-?\d+(?:\s*,\s*-?\d+)*`), goType: reflect.TypeFor[[]int64](), fill: fillBare, convert: listOf[int64](intOf)},
	"[]float":   {pattern: bare(`-?\d+(?:\.\d+)?(?:\s*,\s*-?\d+(?:\.\d+)?)*`), goType: reflect.TypeFor[[]float64](), fill: fillBare, convert: listOf[float64](floatOf)},
	"[]bool":    {pattern: `((?:true|false)(?:\s*,\s*(?:true|false))*)`, goType: reflect.TypeFor[[]bool](), fill: fillNone, convert: listOf[bool](boolOf)},
}

func typeOf(name string) (Type, error) {
	if values, ok := strings.CutPrefix(name, "enum:"); ok {
		words := strings.Split(values, ",")
		for i, w := range words {
			if w == "" {
				return Type{}, errors.New("{enum} has an empty value")
			}
			words[i] = regexp.QuoteMeta(w)
		}
		return Type{Name: name, pattern: "(" + strings.Join(words, "|") + ")", goType: typeOfString, fill: fillNone, convert: word}, nil
	}
	t, ok := types[name]
	if !ok {
		return Type{}, fmt.Errorf("unknown placeholder {%s}", name)
	}
	t.Name = name
	return t, nil
}

func word(s string) (any, error) { return s, nil }

// unescape removes the escapes of a quoted value's double quotes, as Cucumber's
// {string} does.
func unescape(s string) string { return strings.ReplaceAll(s, `\"`, `"`) }

func regexpOf(s string) (any, error) {
	if _, err := regexp.Compile(s); err != nil {
		return nil, err //nolint:wrapcheck // Type.Convert names the value
	}
	return s, nil
}

func globOf(s string) (any, error) {
	if err := pattern.ValidPattern(s); err != nil {
		return nil, err
	}
	return s, nil
}

func urlOf(s string) (any, error) {
	u, err := url.Parse(s)
	if err != nil {
		return nil, err //nolint:wrapcheck // Type.Convert names the value
	}
	if !u.IsAbs() || u.Host == "" {
		return nil, errors.New("not an absolute URL")
	}
	return s, nil
}

func intOf(s string) (any, error) {
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err //nolint:wrapcheck // Type.Convert names the value
}

func floatOf(s string) (any, error) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err //nolint:wrapcheck // Type.Convert names the value
}

func boolOf(s string) (any, error) {
	v, err := strconv.ParseBool(s)
	return v, err //nolint:wrapcheck // Type.Convert names the value
}

func durationOf(s string) (any, error) {
	v, err := time.ParseDuration(s)
	return v, err //nolint:wrapcheck // Type.Convert names the value
}

func dateOf(s string) (any, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, err //nolint:wrapcheck // Type.Convert names the value
	}
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
}

func timestampOf(s string) (any, error) {
	v, err := time.Parse(time.RFC3339Nano, s)
	return v, err //nolint:wrapcheck // Type.Convert names the value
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
				return nil, err //nolint:wrapcheck // Type.Convert names the value
			}
			return Size(f * u.bytes), nil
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
