// Package binding turns the steps of sentences declared in the placeholder notation
// into typed calls. A Declaration reads a step's text: the regular expression of its
// sentence and how each captured text becomes its parameter's value (Parse, Declare).
// A Binder gives godog a step function per declaration that fills each value's dynamic
// values, decodes (WithDecoder) or converts them to the bound function's parameters,
// and calls it inside the scenario's step scope. Format writes a value back in the
// notation.
package binding

import (
	"context"
	"fmt"
	"reflect"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// Binder binds declarations to functions, filling their values with its Resolver
// before converting them.
type Binder struct {
	resolve  Resolver
	begin    func() error
	end      func()
	decoders map[decoderKey]decodeFunc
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
// value that expression.Expression.Accepts allows, and returns an error or
// (context.Context, error).
func (b *Binder) Bind(declaration string, fn any) (string, any, error) {
	d, err := Parse(declaration)
	if err != nil {
		return "", nil, err
	}
	f := reflect.ValueOf(fn)
	decoders, err := b.check(d, f.Type())
	if err != nil {
		return "", nil, err
	}
	return d.Regexp, b.step(d, func(ctx reflect.Value, in []reflect.Value) []reflect.Value {
		args, err := argsOf(ctx.Interface().(context.Context), d, f.Type(), in, b.resolve, decoders) //nolint:forcetypeassert // godog passes a context first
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
func (b *Binder) StepFunc(d Declaration, fn func(ctx context.Context, values []any) error) any {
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
func (b *Binder) step(d Declaration, call func(ctx reflect.Value, in []reflect.Value) []reflect.Value) any {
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

// check checks fn can take d's values, and returns the decoder of each value, nil
// where it is converted instead.
func (b *Binder) check(d Declaration, fn reflect.Type) ([]decodeFunc, error) {
	if fn.Kind() != reflect.Func || fn.NumIn() == 0 || fn.In(0) != typeOfContext {
		return nil, fmt.Errorf("binding: %q: %v does not take a context first", d.Text, fn)
	}
	returnsError := fn.NumOut() == 1 && fn.Out(0) == typeOfError
	returnsContext := fn.NumOut() == 2 && fn.Out(0) == typeOfContext && fn.Out(1) == typeOfError
	if !returnsError && !returnsContext {
		return nil, fmt.Errorf("binding: %q: %v returns neither error nor (context.Context, error)", d.Text, fn)
	}
	decoders, params := b.decodersOf(d, fn)
	return decoders, d.Accepts(params)
}

// argsOf fills in, what godog passed after the context, and decodes or converts each
// value to fn's parameter.
func argsOf(ctx context.Context, d Declaration, fn reflect.Type, in []reflect.Value, resolve Resolver, decoders []decodeFunc) ([]reflect.Value, error) {
	vs, err := values(ctx, d, in, resolve)
	if err != nil {
		return nil, err
	}
	out := make([]reflect.Value, len(vs))
	for i, v := range vs {
		if decoders[i] != nil {
			if out[i], err = decoders[i](v); err != nil {
				return nil, fmt.Errorf("{%s}: %w", valueName(d, i), err)
			}
			continue
		}
		if out[i], err = step.Convert(v, fn.In(i+1)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func errorValue(err error) reflect.Value {
	return reflect.ValueOf(&err).Elem()
}
