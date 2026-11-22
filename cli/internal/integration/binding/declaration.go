package binding

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// Declaration is a sentence declaration as Hecate reads a step: its expression, the
// regular expression a step's text must match, with one group per parameter, and how
// each captured text becomes the parameter's value.
type Declaration struct {
	expression.Expression
	// Regexp is the anchored regular expression a step's text must match. A block
	// stands for the step's closing colon.
	Regexp   string
	captures []capture
}

// Parse reads text as a Declaration.
func Parse(text string) (Declaration, error) {
	e, err := expression.Parse(text)
	if err != nil {
		return Declaration{}, err
	}
	return Declare(e)
}

// MustParse is Parse for declarations known to be valid, such as Hecate's own grammar.
func MustParse(text string) Declaration {
	d, err := Parse(text)
	if err != nil {
		panic(err)
	}
	return d
}

// Declare builds e's Declaration. It fails on a parameter type Hecate cannot capture.
func Declare(e expression.Expression) (Declaration, error) {
	if len(e.Words) != len(e.Parameters)+1 {
		return Declaration{}, fmt.Errorf("binding: %q: %d words around %d parameters", e.Text, len(e.Words), len(e.Parameters))
	}
	d := Declaration{Expression: e, captures: make([]capture, len(e.Parameters))}
	var b strings.Builder
	b.WriteString("^")
	for i, p := range e.Parameters {
		c, ok := captures[p.Type]
		if !ok {
			return Declaration{}, fmt.Errorf("binding: %q: {%s} has no capture", e.Text, p.Name)
		}
		d.captures[i] = c
		b.WriteString(regexp.QuoteMeta(e.Words[i]))
		b.WriteString(c.pattern(p))
	}
	tail := e.Words[len(e.Parameters)]
	if e.Block != expression.NoBlock {
		tail = strings.TrimSuffix(tail, " ") + ":"
	}
	b.WriteString(regexp.QuoteMeta(tail))
	b.WriteString("$")
	d.Regexp = b.String()
	return d, nil
}

// Values converts a step's captures, one text per parameter, and its block, a
// step.Table or a step.DocString (ignored without one), to the declaration's values:
// each parameter's value, then the block. A nil resolve leaves dynamic values as
// written; otherwise each value, table cell and doc string is filled with it first.
func (d Declaration) Values(ctx context.Context, captures []string, block any, resolve Resolver) ([]any, error) {
	var fill filler
	if resolve != nil {
		fill = func(text string) (string, error) { return resolve(ctx, text) }
	}
	out := make([]any, 0, len(captures)+1)
	for i, p := range d.Parameters {
		v, err := d.captures[i].value(p, captures[i], fill)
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
