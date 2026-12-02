package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

type Declaration struct {
	expression.Expression
	// Anchored; a block stands for the step's closing colon.
	Regexp          string
	types           []ParameterType
	literalMatchers []*regexp.Regexp
	matcher         *regexp.Regexp
	// Wraps ErrUndefinedType: the sentence names a type only a project may define. Check lets it pass, the catalog's
	// UndefinedTypes refusing the project as a whole; a step that runs it all the same fails with it.
	undefined error
}

func Declare(e expression.Expression, types ParameterTypes) (Declaration, error) {
	if len(e.Words) != len(e.Parameters)+1 {
		return Declaration{}, fmt.Errorf("runtime: %q: %d words around %d parameters", e.Text, len(e.Words), len(e.Parameters))
	}
	d := Declaration{Expression: e, types: make([]ParameterType, len(e.Parameters)), literalMatchers: make([]*regexp.Regexp, len(e.Parameters))}
	var b strings.Builder
	b.WriteString("^")
	for i, p := range e.Parameters {
		t, err := types.lookup(p)
		if errors.Is(err, ErrUndefinedType) {
			// Captures as a string does: whatever the type's base, its values are among them.
			t = builtinByName["string"]
			d.undefined = cmp.Or(d.undefined, fmt.Errorf("runtime: %q: %w", e.Text, err))
		} else if err != nil {
			return Declaration{}, fmt.Errorf("runtime: %q: %w", e.Text, err)
		}
		if p.Quoted && !t.quotable {
			return Declaration{}, fmt.Errorf("runtime: %q: {%s} cannot be quoted", e.Text, p.Name)
		}
		d.types[i], d.literalMatchers[i] = t, t.literalMatcher(p)
		b.WriteString(regexp.QuoteMeta(e.Words[i]))
		b.WriteString(t.capturePattern(p))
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

// Compiled once: every copy of d shares it.
func (d Declaration) Matcher() *regexp.Regexp { return d.matcher }

func (d Declaration) Match(text string) (captures []string, ok bool) {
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
			err = d.types[i].checkTemplates(p, captures[i])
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
	return d.types[i].value(d.Parameters[i], raw, fill, d.literalMatchers[i])
}

func (d Declaration) values(ctx context.Context, captures []string, block any, resolve Resolver) ([]any, error) {
	if d.undefined != nil {
		return nil, d.undefined
	}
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
		t, err := d.fillTable(table, fill)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	case expression.DocStringBlock:
		doc, _ := block.(step.DocString)
		doc, err := d.fillDocString(doc, fill)
		if err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, nil
}

func (d Declaration) argsOf(fn reflect.Type, vs []any, decoders []decodeFunc) ([]reflect.Value, error) {
	out := make([]reflect.Value, len(vs))
	for i, v := range vs {
		var err error
		if decoders[i] != nil {
			out[i], err = decoders[i](v)
		} else {
			out[i], err = step.Convert(v, fn.In(i+1))
		}
		if err != nil {
			return nil, fmt.Errorf("{%s}: %w", d.valueName(i), err)
		}
	}
	return out, nil
}

func (d Declaration) valueTypes() []reflect.Type {
	types := make([]reflect.Type, 0, len(d.Parameters)+1)
	for _, p := range d.Parameters {
		types = append(types, p.GoType())
	}
	switch d.Block {
	case expression.TableBlock:
		types = append(types, typeOfTable)
	case expression.DocStringBlock:
		types = append(types, typeOfDocString)
	}
	return types
}

func (d Declaration) valueName(i int) string {
	if i < len(d.Parameters) {
		return d.Parameters[i].Name
	}
	if d.Block == expression.TableBlock {
		return "table"
	}
	return "docstring"
}

// godog converts nothing for it: the context, one string per placeholder, then the block.
func (d Declaration) stepType() reflect.Type {
	in := []reflect.Type{typeOfContext}
	for range d.Parameters {
		in = append(in, typeOfString)
	}
	switch d.Block {
	case expression.TableBlock:
		in = append(in, typeOfGodogTable)
	case expression.DocStringBlock:
		in = append(in, typeOfGodogDocString)
	}
	return reflect.FuncOf(in, []reflect.Type{typeOfContext, typeOfError}, false)
}
