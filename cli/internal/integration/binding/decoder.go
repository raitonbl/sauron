package binding

import (
	"reflect"

	"github.com/delfimarime/hecate/plugin-sdk/step"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

var (
	typeOfTable     = reflect.TypeFor[step.Table]()
	typeOfDocString = reflect.TypeFor[step.DocString]()
)

// decodeFunc turns a value a step gives into the value a bound function takes.
type decodeFunc func(any) (reflect.Value, error)

// decoderKey is the type a step gives and the type a bound function takes.
type decoderKey struct {
	from, to reflect.Type
}

// WithDecoder has the Binder give a function's parameter of type To what decode returns
// for the value of type From the step gives, once filled: a table read as typed rows,
// or a status checked against the known ones. A value decode refuses fails the step
// before the function runs.
func WithDecoder[From, To any](decode func(From) (To, error)) Option {
	key := decoderKey{from: reflect.TypeFor[From](), to: reflect.TypeFor[To]()}
	return func(b *Binder) {
		if b.decoders == nil {
			b.decoders = map[decoderKey]decodeFunc{}
		}
		b.decoders[key] = func(v any) (reflect.Value, error) {
			to, err := decode(v.(From)) //nolint:forcetypeassert // looked up under the type of v
			if err != nil {
				return reflect.Value{}, err
			}
			return reflect.ValueOf(&to).Elem(), nil
		}
	}
}

// decodersOf returns, for each of d's values, the decoder from the type the step gives
// to fn's parameter, nil where there is none, and the parameters with each decoded one
// replaced by the type the step gives.
func (b *Binder) decodersOf(d Declaration, fn reflect.Type) ([]decodeFunc, []reflect.Type) {
	types := valueTypes(d)
	decoders := make([]decodeFunc, fn.NumIn()-1)
	params := make([]reflect.Type, fn.NumIn()-1)
	for i := range params {
		params[i] = fn.In(i + 1)
		if i >= len(types) {
			continue
		}
		if decode, ok := b.decoders[decoderKey{from: types[i], to: params[i]}]; ok {
			decoders[i], params[i] = decode, types[i]
		}
	}
	return decoders, params
}

// valueTypes are the types of the values a step of d gives: one per parameter, then the
// block.
func valueTypes(d Declaration) []reflect.Type {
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

// valueName names d's i-th value as its placeholder is written.
func valueName(d Declaration, i int) string {
	if i < len(d.Parameters) {
		return d.Parameters[i].Name
	}
	if d.Block == expression.TableBlock {
		return "table"
	}
	return "docstring"
}
