// Package binding binds sentences declared in the placeholder notation to godog. A
// Binder gives godog a step function per declaration that fills each value's dynamic
// values, converts them to the bound function's parameters, and calls it inside the
// scenario's step scope.
package binding

import (
	"context"
	"fmt"
	"reflect"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

var (
	typeOfContext        = reflect.TypeFor[context.Context]()
	typeOfError          = reflect.TypeFor[error]()
	typeOfString         = reflect.TypeFor[string]()
	typeOfGodogTable     = reflect.TypeFor[*godog.Table]()
	typeOfGodogDocString = reflect.TypeFor[*godog.DocString]()
)

// stepType is the type of the step functions godog is given for d: the context, one
// string per placeholder, then the block, returning (context.Context, error). godog
// converts nothing for it.
func stepType(d notation.Declaration) reflect.Type {
	in := []reflect.Type{typeOfContext}
	for range d.Types {
		in = append(in, typeOfString)
	}
	switch d.Block {
	case notation.TableBlock:
		in = append(in, typeOfGodogTable)
	case notation.DocStringBlock:
		in = append(in, typeOfGodogDocString)
	}
	return reflect.FuncOf(in, []reflect.Type{typeOfContext, typeOfError}, false)
}

// values converts what godog passed to a step function of stepType, after the context:
// each placeholder's value, then the block as a notation.Table or a notation.DocString,
// filled with resolve when it is not nil.
func values(ctx context.Context, d notation.Declaration, args []reflect.Value, resolve notation.Resolver) ([]any, error) {
	captures := make([]string, len(d.Types))
	for i := range d.Types {
		captures[i] = args[i].String()
	}
	var block any
	switch d.Block {
	case notation.TableBlock:
		block = tableOf(args[len(d.Types)].Interface().(*godog.Table))
	case notation.DocStringBlock:
		block = docStringOf(args[len(d.Types)].Interface().(*godog.DocString))
	}
	return d.Values(ctx, captures, block, resolve)
}

// tableOf is t as a notation.Table, its first row as the header.
func tableOf(t *godog.Table) notation.Table {
	var out notation.Table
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

// docStringOf is d as a notation.DocString.
func docStringOf(d *godog.DocString) notation.DocString {
	if d == nil {
		return notation.DocString{}
	}
	return notation.DocString{Content: d.Content, MediaType: d.MediaType}
}

// Binder binds declarations to functions, filling their values with its Resolver
// before converting them.
type Binder struct {
	resolve notation.Resolver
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
func NewBinder(resolve notation.Resolver, opts ...Option) *Binder {
	b := &Binder{resolve: resolve}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

// Bind returns the regular expression of declaration and a step function for godog that
// fills and converts each value and calls fn. fn takes a context, one parameter per
// value that notation.Declaration.Accepts allows, and returns an error or
// (context.Context, error).
func (b *Binder) Bind(declaration string, fn any) (string, any, error) {
	d, err := notation.Parse(declaration)
	if err != nil {
		return "", nil, err
	}
	f := reflect.ValueOf(fn)
	if err := check(d, f.Type()); err != nil {
		return "", nil, err
	}
	return d.Regexp, b.step(d, func(ctx reflect.Value, in []reflect.Value) []reflect.Value {
		args, err := argsOf(ctx.Interface().(context.Context), d, f.Type(), in, b.resolve) //nolint:forcetypeassert // godog passes a context first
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

// StepFunc returns a step function for godog of d's step type that fills and converts
// each value and calls fn with them.
func (b *Binder) StepFunc(d notation.Declaration, fn func(ctx context.Context, values []any) error) any {
	return b.step(d, func(ctx reflect.Value, in []reflect.Value) []reflect.Value {
		c := ctx.Interface().(context.Context) //nolint:forcetypeassert // godog passes a context first
		values, err := values(c, d, in, b.resolve)
		if err == nil {
			err = fn(c, values)
		}
		if err != nil {
			return []reflect.Value{ctx, errorValue(err)}
		}
		return []reflect.Value{ctx, reflect.Zero(typeOfError)}
	})
}

// step makes a step function of d's step type that runs call within the step scope.
func (b *Binder) step(d notation.Declaration, call func(ctx reflect.Value, in []reflect.Value) []reflect.Value) any {
	return reflect.MakeFunc(stepType(d), func(in []reflect.Value) []reflect.Value {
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

func check(d notation.Declaration, fn reflect.Type) error {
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

// argsOf fills and converts in, what godog passed after the context, to fn's parameters.
func argsOf(ctx context.Context, d notation.Declaration, fn reflect.Type, in []reflect.Value, resolve notation.Resolver) ([]reflect.Value, error) {
	vs, err := values(ctx, d, in, resolve)
	if err != nil {
		return nil, err
	}
	out := make([]reflect.Value, len(vs))
	for i, v := range vs {
		if out[i], err = notation.Convert(v, fn.In(i+1)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func errorValue(err error) reflect.Value {
	return reflect.ValueOf(&err).Elem()
}
