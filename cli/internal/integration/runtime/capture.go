package runtime

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// capture is how a step's text gives a parameter type's value: the regular expression
// that captures it, where it may hold a dynamic value, and how the filled text converts.
type capture struct {
	// pattern is the regular expression of p, with one capture group.
	pattern func(p expression.Parameter) string
	fill    fillMode
	// convert turns the filled text into the value; nil for fillItems.
	convert func(string) (any, error)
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

// captures are the capture of every parameter type of expression.Names.
var captures = map[string]capture{
	"string":    {pattern: quotedValue, fill: fillQuoted, convert: word},
	"regexp":    {pattern: quotedValue, fill: fillQuoted, convert: regexpOf},
	"glob":      {pattern: quotedValue, fill: fillQuoted, convert: globOf},
	"url":       {pattern: quotedValue, fill: fillQuoted, convert: urlOf},
	"status":    {pattern: fixed(`([A-Z_]+)`), fill: fillNone, convert: word},
	"int":       {pattern: bare(`-?\d+`), fill: fillBare, convert: intOf},
	"float":     {pattern: bare(`-?\d+(?:\.\d+)?`), fill: fillBare, convert: floatOf},
	"bool":      {pattern: fixed(`(true|false)`), fill: fillNone, convert: boolOf},
	"duration":  {pattern: bare(`(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+`), fill: fillBare, convert: durationOf},
	"date":      {pattern: bare(`\d{4}-\d{2}-\d{2}`), fill: fillBare, convert: dateOf},
	"timestamp": {pattern: bare(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`), fill: fillBare, convert: timestampOf},
	"size":      {pattern: bare(`\d+(?:\.\d+)?(?:B|KB|MB|GB|TB|KiB|MiB|GiB|TiB)`), fill: fillBare, convert: sizeOf},
	"[]string":  {pattern: fixed(`("` + quoted + `"(?:\s*,\s*"` + quoted + `")*)`), fill: fillItems},
	"[]int":     {pattern: bare(`-?\d+(?:\s*,\s*-?\d+)*`), fill: fillBare, convert: listOf[int64](intOf)},
	"[]float":   {pattern: bare(`-?\d+(?:\.\d+)?(?:\s*,\s*-?\d+(?:\.\d+)?)*`), fill: fillBare, convert: listOf[float64](floatOf)},
	"[]bool":    {pattern: fixed(`((?:true|false)(?:\s*,\s*(?:true|false))*)`), fill: fillNone, convert: listOf[bool](boolOf)},
	"enum":      {pattern: choices, fill: fillNone, convert: word},
}

// choices is the capture group of an enum: one of its words.
func choices(p expression.Parameter) string {
	words := make([]string, len(p.Choices))
	for i, w := range p.Choices {
		words[i] = regexp.QuoteMeta(w)
	}
	return "(" + strings.Join(words, "|") + ")"
}

// value converts raw, the text c captured for p, filling its dynamic values with fill
// first; a nil fill leaves them as written.
func (c capture) value(p expression.Parameter, raw string, fill filler) (any, error) {
	if fill == nil {
		fill = func(s string) (string, error) { return s, nil }
	}
	text := raw
	var err error
	switch c.fill {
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
	v, err := c.convert(text)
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
		return nil, err //nolint:wrapcheck // capture.value names the value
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
		return nil, err //nolint:wrapcheck // capture.value names the value
	}
	if !u.IsAbs() || u.Host == "" {
		return nil, errors.New("not an absolute URL")
	}
	return s, nil
}

func intOf(s string) (any, error) {
	v, err := strconv.ParseInt(s, 10, 64)
	return v, err //nolint:wrapcheck // capture.value names the value
}

func floatOf(s string) (any, error) {
	v, err := strconv.ParseFloat(s, 64)
	return v, err //nolint:wrapcheck // capture.value names the value
}

func boolOf(s string) (any, error) {
	v, err := strconv.ParseBool(s)
	return v, err //nolint:wrapcheck // capture.value names the value
}

func durationOf(s string) (any, error) {
	v, err := time.ParseDuration(s)
	return v, err //nolint:wrapcheck // capture.value names the value
}

func dateOf(s string) (any, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return nil, err //nolint:wrapcheck // capture.value names the value
	}
	return step.Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
}

func timestampOf(s string) (any, error) {
	v, err := time.Parse(time.RFC3339Nano, s)
	return v, err //nolint:wrapcheck // capture.value names the value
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
				return nil, err //nolint:wrapcheck // capture.value names the value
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
