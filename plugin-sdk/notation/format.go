package notation

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var valueTypes = []reflect.Type{typeOfString, typeOfInt, typeOfFloat, typeOfBool, typeOfDuration, typeOfTime, typeOfDate, typeOfSize}

// Value returns v as a placeholder's value: a string, an int64, a float64, a bool, a
// time.Duration, a time.Time, a Date, a Size, or a slice of one of them. A value of the
// same kind family becomes its placeholder's type, such as an int to an int64; anything
// else, a Table or a DocString included, is an error.
func Value(v any) (any, error) {
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return nil, fmt.Errorf("notation: no value")
	}
	if rv.Kind() == reflect.Slice {
		to, ok := valueType(rv.Type().Elem())
		if !ok && rv.Type().Elem().Kind() == reflect.Interface && rv.Len() > 0 {
			to, ok = valueType(rv.Index(0).Elem().Type())
		}
		if !ok {
			return nil, fmt.Errorf("notation: a %T is not a placeholder's value", v)
		}
		out, err := Convert(v, reflect.SliceOf(to))
		if err != nil {
			return nil, err
		}
		return out.Interface(), nil
	}
	to, ok := valueType(rv.Type())
	if !ok {
		return nil, fmt.Errorf("notation: a %T is not a placeholder's value", v)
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

// Format writes a placeholder's value in the notation, so that it converts back to the
// same value where a placeholder of its type expects it. A list is written with its
// items separated by commas.
func Format(v any) (string, error) {
	v, err := Value(v)
	if err != nil {
		return "", err
	}
	switch x := v.(type) {
	case string:
		return x, nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case bool:
		return strconv.FormatBool(x), nil
	case time.Duration:
		return x.String(), nil
	case time.Time:
		return x.Format(time.RFC3339Nano), nil
	case Date:
		return x.String(), nil
	case Size:
		return strconv.FormatInt(int64(x), 10) + "B", nil
	}
	rv := reflect.ValueOf(v)
	items := make([]string, rv.Len())
	for i := range items {
		if items[i], err = Format(rv.Index(i).Interface()); err != nil {
			return "", err
		}
	}
	return strings.Join(items, ", "), nil
}
