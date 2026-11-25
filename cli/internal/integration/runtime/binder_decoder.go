package runtime

import (
	"reflect"

	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

var (
	typeOfTable     = reflect.TypeFor[step.Table]()
	typeOfDocString = reflect.TypeFor[step.DocString]()
)

type decodeFunc func(any) (reflect.Value, error)

type decoderKey struct {
	from, to reflect.Type
}

// A value decode refuses fails the step before the function runs.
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

func valueName(d Declaration, i int) string {
	if i < len(d.Parameters) {
		return d.Parameters[i].Name
	}
	if d.Block == expression.TableBlock {
		return "table"
	}
	return "docstring"
}
