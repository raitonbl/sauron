package runtime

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

// Invoker is what a bound step calls with its values, once filled and converted:
// Method adapts a typed function, InvokerFunc takes the values as they are.
type Invoker interface {
	// compile checks the Invoker can take d's values, with b's decoders, and returns
	// the call a step of d makes.
	compile(d Declaration, b *Binder) (invocation, error)
}

// invocation calls what an Invoker adapts with a step's values, and returns the
// context the step returns.
type invocation func(ctx context.Context, values []any) (context.Context, error)

// InvokerFunc is an Invoker that takes a step's values as the declaration gives them.
type InvokerFunc func(ctx context.Context, values []any) error

func (f InvokerFunc) compile(Declaration, *Binder) (invocation, error) {
	return func(ctx context.Context, values []any) (context.Context, error) {
		return ctx, f(ctx, values)
	}, nil
}

// Method is the Invoker of fn, which takes a context, one parameter per value that
// expression.Expression.Accepts allows, and returns an error or (context.Context,
// error). Each value is decoded (WithDecoder) or converted to fn's parameter.
func Method(fn any) Invoker {
	return method{fn: reflect.ValueOf(fn)}
}

type method struct {
	fn reflect.Value
}

func (m method) compile(d Declaration, b *Binder) (invocation, error) {
	if !m.fn.IsValid() {
		return nil, fmt.Errorf("runtime: %q: no function", d.Text)
	}
	fn := m.fn.Type()
	decoders, err := b.check(d, fn)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, values []any) (context.Context, error) {
		args, err := argsOf(d, fn, values, decoders)
		if err != nil {
			return ctx, err
		}
		out := m.fn.Call(append([]reflect.Value{reflect.ValueOf(&ctx).Elem()}, args...))
		err, _ = out[len(out)-1].Interface().(error)
		if len(out) == 2 {
			ctx, _ = out[0].Interface().(context.Context)
		}
		return ctx, err
	}, nil
}

// StepFunc returns a step function for godog of d's step type that fills and converts
// each value and calls inv with them, inside the step scope. It fails when inv cannot
// take d's values.
func (b *Binder) StepFunc(d Declaration, inv Invoker) (any, error) {
	call, err := inv.compile(d, b)
	if err != nil {
		return nil, err
	}
	return reflect.MakeFunc(stepType(d), func(in []reflect.Value) []reflect.Value {
		ctx := in[0].Interface().(context.Context) //nolint:forcetypeassert // godog passes a context first
		if b.begin != nil {
			if err := b.begin(); err != nil {
				return []reflect.Value{in[0], errorValue(err)}
			}
		}
		if b.end != nil {
			defer b.end()
		}
		vs, err := values(ctx, d, in[1:], b.resolve)
		if err != nil {
			return []reflect.Value{in[0], errorValue(err)}
		}
		out, err := call(ctx, vs)
		return []reflect.Value{reflect.ValueOf(&out).Elem(), errorValue(err)}
	}).Interface(), nil
}

// check checks fn can take d's values, and returns the decoder of each value, nil
// where it is converted instead.
func (b *Binder) check(d Declaration, fn reflect.Type) ([]decodeFunc, error) {
	if fn.Kind() != reflect.Func || fn.NumIn() == 0 || fn.In(0) != typeOfContext {
		return nil, fmt.Errorf("runtime: %q: %v does not take a context first", d.Text, fn)
	}
	returnsError := fn.NumOut() == 1 && fn.Out(0) == typeOfError
	returnsContext := fn.NumOut() == 2 && fn.Out(0) == typeOfContext && fn.Out(1) == typeOfError
	if !returnsError && !returnsContext {
		return nil, fmt.Errorf("runtime: %q: %v returns neither error nor (context.Context, error)", d.Text, fn)
	}
	decoders, params := b.decodersOf(d, fn)
	return decoders, d.Accepts(params)
}

// argsOf decodes or converts each of vs, d's values, to fn's parameter.
func argsOf(d Declaration, fn reflect.Type, vs []any, decoders []decodeFunc) ([]reflect.Value, error) {
	out := make([]reflect.Value, len(vs))
	for i, v := range vs {
		var err error
		if decoders[i] != nil {
			out[i], err = decoders[i](v)
		} else {
			out[i], err = step.Convert(v, fn.In(i+1))
		}
		if err != nil {
			return nil, fmt.Errorf("{%s}: %w", valueName(d, i), err)
		}
	}
	return out, nil
}

func errorValue(err error) reflect.Value {
	return reflect.ValueOf(&err).Elem()
}
