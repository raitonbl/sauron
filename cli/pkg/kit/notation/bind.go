package notation

import (
	"context"
	"fmt"
	"reflect"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
)

var (
	typeOfContext        = reflect.TypeFor[context.Context]()
	typeOfError          = reflect.TypeFor[error]()
	typeOfGodogTable     = reflect.TypeFor[*godog.Table]()
	typeOfGodogDocString = reflect.TypeFor[*godog.DocString]()
	typeOfTable          = reflect.TypeFor[Table]()
	typeOfDocString      = reflect.TypeFor[DocString]()
)

// StepType is the type of the step functions godog is given for d: the context, one
// string per placeholder, then the block, returning (context.Context, error). godog
// converts nothing for it.
func (d Declaration) StepType() reflect.Type {
	in := []reflect.Type{typeOfContext}
	for range d.Types {
		in = append(in, typeOfString)
	}
	switch d.Block {
	case TableBlock:
		in = append(in, typeOfGodogTable)
	case DocStringBlock:
		in = append(in, typeOfGodogDocString)
	}
	return reflect.FuncOf(in, []reflect.Type{typeOfContext, typeOfError}, false)
}

// Values converts what godog passed to a step function of StepType, after the context:
// each placeholder's value, then the block as a Table or a DocString. A nil resolve
// leaves dynamic values as written; otherwise each value, table cell and doc string is
// filled with it first.
func (d Declaration) Values(ctx context.Context, args []reflect.Value, resolve Resolver) ([]any, error) {
	var fill filler
	if resolve != nil {
		fill = func(text string) (string, error) { return resolve(ctx, text) }
	}
	out := make([]any, 0, len(args))
	for i, t := range d.Types {
		v, err := t.convertFilled(args[i].String(), fill)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	switch d.Block {
	case TableBlock:
		t, err := fillTable(TableOf(args[len(d.Types)].Interface().(*godog.Table)), fill)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	case DocStringBlock:
		doc := DocStringOf(args[len(d.Types)].Interface().(*godog.DocString))
		if fill != nil {
			content, err := fill(doc.Content)
			if err != nil {
				return nil, fmt.Errorf("{docstring}: %w", err)
			}
			doc.Content = content
		}
		out = append(out, doc)
	}
	return out, nil
}

func fillTable(t Table, fill filler) (Table, error) {
	if fill == nil {
		return t, nil
	}
	out := Table{Header: make([]string, len(t.Header)), Rows: make([][]string, len(t.Rows))}
	cell := func(row int, s string) (string, error) {
		v, err := fill(s)
		if err != nil {
			return "", fmt.Errorf("{table} row %d: %w", row+1, err)
		}
		return v, nil
	}
	var err error
	for j, c := range t.Header {
		if out.Header[j], err = cell(0, c); err != nil {
			return Table{}, err
		}
	}
	for i, row := range t.Rows {
		out.Rows[i] = make([]string, len(row))
		for j, c := range row {
			if out.Rows[i][j], err = cell(i+1, c); err != nil {
				return Table{}, err
			}
		}
	}
	return out, nil
}

// TableOf is t as a Table.
func TableOf(t *godog.Table) Table {
	var out Table
	if t == nil {
		return out
	}
	for i, row := range t.Rows {
		cells := make([]string, len(row.Cells))
		for j, c := range row.Cells {
			cells[j] = c.Value
		}
		if i == 0 {
			out.Header = cells
			continue
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

// godogTableOf is t as godog's own table, its header as the first row.
func godogTableOf(t Table) *godog.Table {
	row := func(cells []string) *messages.PickleTableRow {
		out := &messages.PickleTableRow{Cells: make([]*messages.PickleTableCell, len(cells))}
		for i, c := range cells {
			out.Cells[i] = &messages.PickleTableCell{Value: c}
		}
		return out
	}
	if t.Header == nil && t.Rows == nil {
		return &godog.Table{}
	}
	out := &godog.Table{Rows: []*messages.PickleTableRow{row(t.Header)}}
	for _, r := range t.Rows {
		out.Rows = append(out.Rows, row(r))
	}
	return out
}

// DocStringOf is d as a DocString.
func DocStringOf(d *godog.DocString) DocString {
	if d == nil {
		return DocString{}
	}
	return DocString{Content: d.Content, MediaType: d.MediaType}
}

// Resolver fills the dynamic values of a text, such as {{ .Values.version }}.
type Resolver func(ctx context.Context, text string) (string, error)

// Binder binds declarations to functions, filling their values with its Resolver
// before converting them.
type Binder struct {
	resolve Resolver
	begin   func() error
	end     func()
}

// Option configures a Binder.
type Option func(*Binder)

// WithStepScope runs begin when a step starts, before its values are filled, and end
// once the step's function returns, whatever happened. A step whose begin fails fails.
func WithStepScope(begin func() error, end func()) Option {
	return func(b *Binder) { b.begin, b.end = begin, end }
}

// NewBinder returns a Binder that fills values with resolve; nil leaves them as written.
func NewBinder(resolve Resolver, opts ...Option) *Binder {
	b := &Binder{resolve: resolve}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// Bind returns the regular expression of declaration and a step function for godog that
// fills and converts each value and calls fn. fn takes a context, one parameter per
// value that Accepts allows, and returns an error or (context.Context, error). A block
// parameter may also be godog's own *godog.Table or *godog.DocString, which it receives
// filled.
func (b *Binder) Bind(declaration string, fn any) (string, any, error) {
	d, err := Parse(declaration)
	if err != nil {
		return "", nil, err
	}
	f := reflect.ValueOf(fn)
	if err := d.check(f.Type()); err != nil {
		return "", nil, err
	}
	return d.Regexp, b.step(d, func(ctx reflect.Value, in []reflect.Value) []reflect.Value {
		args, err := d.args(ctx.Interface().(context.Context), f.Type(), in, b.resolve) //nolint:forcetypeassert // godog passes a context first
		if err != nil {
			return []reflect.Value{ctx, errorValue(err)}
		}
		out := f.Call(append([]reflect.Value{ctx}, args...))
		if len(out) == 1 {
			return []reflect.Value{ctx, out[0]}
		}
		return out
	}), nil
}

// MustBind is Bind for declarations and functions known to match, such as Hecate's own
// grammar and methods.
func (b *Binder) MustBind(declaration string, fn any) (string, any) {
	expr, step, err := b.Bind(declaration, fn)
	if err != nil {
		panic(err)
	}
	return expr, step
}

// StepFunc returns a step function for godog of d's StepType that fills and converts
// each value and calls fn with them.
func (b *Binder) StepFunc(d Declaration, fn func(ctx context.Context, values []any) error) any {
	return b.step(d, func(ctx reflect.Value, in []reflect.Value) []reflect.Value {
		c := ctx.Interface().(context.Context) //nolint:forcetypeassert // godog passes a context first
		values, err := d.Values(c, in, b.resolve)
		if err == nil {
			err = fn(c, values)
		}
		if err != nil {
			return []reflect.Value{ctx, errorValue(err)}
		}
		return []reflect.Value{ctx, reflect.Zero(typeOfError)}
	})
}

// step makes a step function of d's StepType that runs call within the step scope.
func (b *Binder) step(d Declaration, call func(ctx reflect.Value, in []reflect.Value) []reflect.Value) any {
	return reflect.MakeFunc(d.StepType(), func(in []reflect.Value) []reflect.Value {
		if b.begin != nil {
			if err := b.begin(); err != nil {
				return []reflect.Value{in[0], errorValue(err)}
			}
		}
		if b.end != nil {
			defer b.end()
		}
		return call(in[0], in[1:])
	}).Interface()
}

// Check reports whether a function of type fn can be bound to declaration.
func Check(declaration string, fn reflect.Type) error {
	d, err := Parse(declaration)
	if err != nil {
		return err
	}
	return d.check(fn)
}

func (d Declaration) check(fn reflect.Type) error {
	if fn.Kind() != reflect.Func || fn.NumIn() == 0 || fn.In(0) != typeOfContext {
		return fmt.Errorf("notation: %q: %v does not take a context first", d.Text, fn)
	}
	returnsError := fn.NumOut() == 1 && fn.Out(0) == typeOfError
	returnsContext := fn.NumOut() == 2 && fn.Out(0) == typeOfContext && fn.Out(1) == typeOfError
	if !returnsError && !returnsContext {
		return fmt.Errorf("notation: %q: %v returns neither error nor (context.Context, error)", d.Text, fn)
	}
	params := make([]reflect.Type, 0, fn.NumIn()-1)
	for i := 1; i < fn.NumIn(); i++ {
		params = append(params, fn.In(i))
	}
	return d.Accepts(params)
}

// args fills and converts in, what godog passed after the context, to fn's parameters.
func (d Declaration) args(ctx context.Context, fn reflect.Type, in []reflect.Value, resolve Resolver) ([]reflect.Value, error) {
	values, err := d.Values(ctx, in, resolve)
	if err != nil {
		return nil, err
	}
	out := make([]reflect.Value, len(values))
	for i, v := range values {
		param := fn.In(i + 1)
		switch param {
		case typeOfGodogTable:
			out[i] = reflect.ValueOf(godogTableOf(v.(Table))) //nolint:forcetypeassert // the block of a TableBlock
			continue
		case typeOfGodogDocString:
			doc := v.(DocString) //nolint:forcetypeassert // the block of a DocStringBlock
			out[i] = reflect.ValueOf(&godog.DocString{Content: doc.Content, MediaType: doc.MediaType})
			continue
		}
		if out[i], err = Convert(v, param); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func errorValue(err error) reflect.Value {
	return reflect.ValueOf(&err).Elem()
}
