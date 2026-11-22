package runtime

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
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

// Custom is a custom placeholder type, which the configuration defines: the scalar
// parameter its value is written and delivered as, and the check the value must pass
// before the step runs.
type Custom struct {
	// Base is a parameter of type string, int, float, bool, or enum with its Choices.
	Base expression.Parameter
	// Check refuses a converted value the type does not take.
	Check func(any) error
}

// customBases are the parameter types a custom type may have as its base.
var customBases = []string{"string", "int", "float", "bool", "enum"}

// Parse reads text as a Declaration, with no custom placeholder.
func Parse(text string) (Declaration, error) {
	e, err := expression.Parse(text)
	if err != nil {
		return Declaration{}, err
	}
	return Declare(e, nil)
}

// MustParse is Parse for declarations known to be valid, such as Hecate's own grammar.
func MustParse(text string) Declaration {
	d, err := Parse(text)
	if err != nil {
		panic(err)
	}
	return d
}

// Declare builds e's Declaration, resolving each custom placeholder in types. It fails
// on a parameter type Hecate cannot capture and on a custom placeholder types lacks.
func Declare(e expression.Expression, types map[string]Custom) (Declaration, error) {
	if len(e.Words) != len(e.Parameters)+1 {
		return Declaration{}, fmt.Errorf("runtime: %q: %d words around %d parameters", e.Text, len(e.Words), len(e.Parameters))
	}
	d := Declaration{Expression: e, captures: make([]capture, len(e.Parameters))}
	var b strings.Builder
	b.WriteString("^")
	for i, p := range e.Parameters {
		c, pattern, err := captureOf(p, types)
		if err != nil {
			return Declaration{}, fmt.Errorf("runtime: %q: %w", e.Text, err)
		}
		d.captures[i] = c
		b.WriteString(regexp.QuoteMeta(e.Words[i]))
		b.WriteString(pattern)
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

// captureOf is p's capture and its pattern. A custom placeholder is captured as its base
// parameter, and its value checked once converted.
func captureOf(p expression.Parameter, types map[string]Custom) (capture, string, error) {
	if p.Type != expression.Custom {
		c, ok := captures[p.Type]
		if !ok {
			return capture{}, "", fmt.Errorf("{%s} has no capture", p.Name)
		}
		return c, c.pattern(p), nil
	}
	t, ok := types[p.Name]
	if !ok {
		return capture{}, "", fmt.Errorf("{%s} is not a type the configuration defines", p.Name)
	}
	if !slices.Contains(customBases, t.Base.Type) {
		return capture{}, "", fmt.Errorf("{%s}: {%s} is not string, int, float, bool or enum", p.Name, t.Base.Type)
	}
	c := captures[t.Base.Type]
	pattern, convert := c.pattern(t.Base), c.convert
	c.convert = func(s string) (any, error) {
		v, err := convert(s)
		if err != nil {
			return nil, err
		}
		return v, t.Check(v)
	}
	return c, pattern, nil
}

// CheckCustom converts the value of each custom placeholder in captures, one text per
// parameter, and reports those its type refuses. A value holding a dynamic value is
// skipped: it is known only when the step runs.
func (d Declaration) CheckCustom(captures []string) error {
	var errs []error
	for i, p := range d.Parameters {
		if p.Type != expression.Custom || strings.Contains(captures[i], "{{") {
			continue
		}
		if _, err := d.captures[i].value(p, captures[i], nil); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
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
