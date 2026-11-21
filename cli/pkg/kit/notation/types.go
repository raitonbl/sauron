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

	"github.com/delfimarime/hecate/cli/pkg/kit/pattern"
)

// Type is a scalar or list placeholder.
type Type struct {
	Name    string
	pattern string // its regular expression, with one capture group
	goType  reflect.Type
	convert func(string) (any, error)
}

// GoType is the type of the values Convert returns.
func (t Type) GoType() reflect.Type { return t.goType }

// Convert turns the text the placeholder captured into its value.
func (t Type) Convert(text string) (any, error) {
	v, err := t.convert(text)
	if err != nil {
		return nil, fmt.Errorf("{%s} %q: %w", t.Name, text, err)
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
	typeOfString   = reflect.TypeFor[string]()
	typeOfInt      = reflect.TypeFor[int64]()
	typeOfFloat    = reflect.TypeFor[float64]()
	typeOfBool     = reflect.TypeFor[bool]()
	typeOfDuration = reflect.TypeFor[time.Duration]()
	typeOfTime     = reflect.TypeFor[time.Time]()
	typeOfDate     = reflect.TypeFor[Date]()
	typeOfSize     = reflect.TypeFor[Size]()
)

var types = map[string]Type{
	"string":    {pattern: `"(` + quoted + `)"`, goType: typeOfString, convert: text},
	"regexp":    {pattern: `"(` + quoted + `)"`, goType: typeOfString, convert: regexpOf},
	"glob":      {pattern: `"(` + quoted + `)"`, goType: typeOfString, convert: globOf},
	"url":       {pattern: `"([A-Za-z][A-Za-z0-9+.-]*://[^"\s]+)"`, goType: typeOfString, convert: urlOf},
	"status":    {pattern: `([A-Z_]+)`, goType: typeOfString, convert: word},
	"int":       {pattern: `(-?\d+)`, goType: typeOfInt, convert: intOf},
	"float":     {pattern: `(-?\d+(?:\.\d+)?)`, goType: typeOfFloat, convert: floatOf},
	"bool":      {pattern: `(true|false)`, goType: typeOfBool, convert: boolOf},
	"duration":  {pattern: `((?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+)`, goType: typeOfDuration, convert: durationOf},
	"date":      {pattern: `(\d{4}-\d{2}-\d{2})`, goType: typeOfDate, convert: dateOf},
	"timestamp": {pattern: `(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2}))`, goType: typeOfTime, convert: timestampOf},
	"size":      {pattern: `(\d+(?:\.\d+)?(?:B|KB|MB|GB|TB|KiB|MiB|GiB|TiB))`, goType: typeOfSize, convert: sizeOf},
	"[]string":  {pattern: `("` + quoted + `"(?:\s*,\s*"` + quoted + `")*)`, goType: reflect.TypeFor[[]string](), convert: stringsOf},
	"[]int":     {pattern: `(-?\d+(?:\s*,\s*-?\d+)*)`, goType: reflect.TypeFor[[]int64](), convert: listOf[int64](intOf)},
	"[]float":   {pattern: `(-?\d+(?:\.\d+)?(?:\s*,\s*-?\d+(?:\.\d+)?)*)`, goType: reflect.TypeFor[[]float64](), convert: listOf[float64](floatOf)},
	"[]bool":    {pattern: `((?:true|false)(?:\s*,\s*(?:true|false))*)`, goType: reflect.TypeFor[[]bool](), convert: listOf[bool](boolOf)},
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
		return Type{Name: name, pattern: "(" + strings.Join(words, "|") + ")", goType: typeOfString, convert: word}, nil
	}
	t, ok := types[name]
	if !ok {
		return Type{}, fmt.Errorf("unknown placeholder {%s}", name)
	}
	t.Name = name
	return t, nil
}

func word(s string) (any, error) { return s, nil }

// text removes the escapes of a quoted value's double quotes, as Cucumber's {string} does.
func text(s string) (any, error) { return strings.ReplaceAll(s, `\"`, `"`), nil }

func regexpOf(s string) (any, error) {
	s = strings.ReplaceAll(s, `\"`, `"`)
	if _, err := regexp.Compile(s); err != nil {
		return nil, err //nolint:wrapcheck // Type.Convert names the value
	}
	return s, nil
}

func globOf(s string) (any, error) {
	s = strings.ReplaceAll(s, `\"`, `"`)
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

func stringsOf(s string) (any, error) {
	var out []string
	for _, m := range quotedItem.FindAllStringSubmatch(s, -1) {
		v, _ := text(m[1])
		out = append(out, v.(string))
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
