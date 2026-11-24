package runtime

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

type Declaration struct {
	expression.Expression
	// Regexp is the anchored regular expression a step's text must match. A block
	// stands for the step's closing colon.
	Regexp  string
	types   []ParameterType
	refills []*regexp.Regexp
	matcher *regexp.Regexp
}

// Declare builds e's Declaration, resolving each placeholder in types. It fails on a
// parameter type Sauron cannot capture, on a custom placeholder types lacks and on a
// quoted placeholder whose type is not text.
func Declare(e expression.Expression, types Types) (Declaration, error) {
	if len(e.Words) != len(e.Parameters)+1 {
		return Declaration{}, fmt.Errorf("runtime: %q: %d words around %d parameters", e.Text, len(e.Words), len(e.Parameters))
	}
	d := Declaration{Expression: e, types: make([]ParameterType, len(e.Parameters)), refills: make([]*regexp.Regexp, len(e.Parameters))}
	var b strings.Builder
	b.WriteString("^")
	for i, p := range e.Parameters {
		t, err := types.lookup(p)
		if err != nil {
			return Declaration{}, fmt.Errorf("runtime: %q: %w", e.Text, err)
		}
		if p.Quoted && !t.quotable {
			return Declaration{}, fmt.Errorf("runtime: %q: {%s} cannot be quoted", e.Text, p.Name)
		}
		d.types[i], d.refills[i] = t, t.refill(p)
		b.WriteString(regexp.QuoteMeta(e.Words[i]))
		b.WriteString(t.pattern(p))
	}
	tail := e.Words[len(e.Parameters)]
	if e.Block != expression.NoBlock {
		tail = strings.TrimSuffix(tail, " ") + ":"
	}
	b.WriteString(regexp.QuoteMeta(tail))
	b.WriteString("$")
	d.Regexp = b.String()
	d.matcher = regexp.MustCompile(d.Regexp)
	return d, nil
}

// Matcher is Regexp compiled once: every copy of d shares it.
func (d Declaration) Matcher() *regexp.Regexp { return d.matcher }

// Match returns the text of each placeholder when text is a step of d.
func (d Declaration) Match(text string) ([]string, bool) {
	m := d.matcher.FindStringSubmatch(text)
	if m == nil {
		return nil, false
	}
	return m[1:], true
}

// A value holding a dynamic value is known only when the step runs, so only its
// templates are checked.
func (d Declaration) Check(captures []string) error {
	var errs []error
	for i, p := range d.Parameters {
		var err error
		if strings.Contains(captures[i], "{{") {
			err = d.types[i].templates(p, captures[i])
		} else {
			_, err = d.value(i, captures[i], nil)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (d Declaration) value(i int, raw string, fill filler) (any, error) {
	return d.types[i].value(d.Parameters[i], raw, fill, d.refills[i])
}

// A nil resolve leaves dynamic values as written.
func (d Declaration) values(ctx context.Context, captures []string, block any, resolve Resolver) ([]any, error) {
	var fill filler
	if resolve != nil {
		fill = func(text string) (string, error) { return resolve(ctx, text) }
	}
	out := make([]any, 0, len(captures)+1)
	for i := range d.Parameters {
		v, err := d.value(i, captures[i], fill)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	switch d.Block {
	case expression.TableBlock:
		table, _ := block.(step.Table)
		t, err := fillTable(table, fill)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	case expression.DocStringBlock:
		doc, _ := block.(step.DocString)
		doc, err := fillDocString(doc, fill)
		if err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, nil
}
