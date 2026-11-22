package step

import (
	"fmt"
	"reflect"
)

var valueTypes = []reflect.Type{typeOfString, typeOfInt, typeOfFloat, typeOfBool, typeOfDuration, typeOfTime, typeOfDate, typeOfSize}

// Value returns v as a placeholder's value: a string, an int64, a float64, a bool, a
// time.Duration, a time.Time, a Date, a Size, or a slice of one of them. A value of the
// same kind family becomes its placeholder's type, such as an int to an int64; anything
// else, a Table or a DocString included, is an error.
func Value(v any) (any, error) {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil, fmt.Errorf("step: no value")
	}
	if rv.Kind() == reflect.Slice {
		to, ok := valueType(rv.Type().Elem())
		if !ok && rv.Type().Elem().Kind() == reflect.Interface && rv.Len() > 0 {
			to, ok = valueType(rv.Index(0).Elem().Type())
		}
		if !ok {
			return nil, fmt.Errorf("step: a %T is not a placeholder's value", v)
		}
		out, err := Convert(v, reflect.SliceOf(to))
		if err != nil {
			return nil, err
		}
		return out.Interface(), nil
	}
	to, ok := valueType(rv.Type())
	if !ok {
		return nil, fmt.Errorf("step: a %T is not a placeholder's value", v)
	}
	out, err := Convert(v, to)
	if err != nil {
		return nil, err
	}
	return out.Interface(), nil
}

// valueType is the placeholder type a value of type t becomes.
func valueType(t reflect.Type) (reflect.Type, bool) {
	for _, vt := range valueTypes {
		if t == vt {
			return vt, true
		}
	}
	switch family(t.Kind()) {
	case 1:
		return typeOfString, true
	case 2:
		return typeOfInt, true
	case 3:
		return typeOfFloat, true
	case 4:
		return typeOfBool, true
	default:
		return nil, false
	}
}
