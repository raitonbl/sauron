package runtime

import (
	"context"
	"fmt"
	"reflect"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

type Binder struct {
	resolve  Resolver
	begin    func()
	end      func()
	decoders map[decoderKey]decodeFunc
}

type Option func(*Binder)

// end runs whatever happened.
func WithStepScope(begin, end func()) Option {
	return func(b *Binder) { b.begin, b.end = begin, end }
}

// A nil resolve leaves values as written.
func NewBinder(resolve Resolver, opts ...Option) *Binder {
	b := &Binder{resolve: resolve}
	for _, opt := range opts {
		opt(b)
	}
	return b
}

type Invoker interface {
	compile(d Declaration, b *Binder) (invocation, error)
}

type invocation func(ctx context.Context, values []any) (context.Context, error)

type InvokerFunc func(ctx context.Context, values []any) error

func (f InvokerFunc) compile(Declaration, *Binder) (invocation, error) {
	return func(ctx context.Context, values []any) (context.Context, error) {
		return ctx, f(ctx, values)
	}, nil
}

// fn takes a context, one parameter per value that expression.Expression.Accepts
// allows, and returns an error or (context.Context, error).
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

func (b *Binder) StepFunc(d Declaration, inv Invoker) (any, error) {
	call, err := inv.compile(d, b)
	if err != nil {
		return nil, err
	}
	return reflect.MakeFunc(stepType(d), func(in []reflect.Value) []reflect.Value {
		ctx := in[0].Interface().(context.Context) //nolint:forcetypeassert // godog passes a context first
		if b.begin != nil {
			b.begin()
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
