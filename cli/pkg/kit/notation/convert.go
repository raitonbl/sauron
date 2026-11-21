package notation

import (
	"fmt"
	"reflect"
)

// assignable reports whether a value of type from can be given to a parameter of type to:
// the same type, an interface it implements, or a type of the same kind family, such as
// int64 to int or string to a named string type. A time.Duration goes only to itself.
func assignable(from, to reflect.Type) bool {
	switch {
	case to.Kind() == reflect.Interface:
		return from.Implements(to)
	case from.AssignableTo(to):
		return true
	case from == typeOfDuration || to == typeOfDuration:
		return false
	case from.Kind() == reflect.Slice && to.Kind() == reflect.Slice:
		return assignable(from.Elem(), to.Elem())
	}
	f := family(from.Kind())
	return f != 0 && f == family(to.Kind())
}

func family(k reflect.Kind) int {
	switch k {
	case reflect.String:
		return 1
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return 2
	case reflect.Float32, reflect.Float64:
		return 3
	case reflect.Bool:
		return 4
	default:
		return 0
	}
}

// Convert gives v to a parameter of type to, under the rules of assignable. An int that
// does not fit fails, and so does each item of a list, such as a decoded []any.
func Convert(v any, to reflect.Type) (reflect.Value, error) {
	return convert(reflect.ValueOf(v), to)
}

func convert(v reflect.Value, to reflect.Type) (reflect.Value, error) {
	if v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	if !v.IsValid() {
		return reflect.Value{}, fmt.Errorf("notation: no value for a %v", to)
	}
	if v.Kind() == reflect.Slice && to.Kind() == reflect.Slice && !v.Type().AssignableTo(to) {
		out := reflect.MakeSlice(to, v.Len(), v.Len())
		for i := range v.Len() {
			item, err := convert(v.Index(i), to.Elem())
			if err != nil {
				return reflect.Value{}, fmt.Errorf("item %d: %w", i, err)
			}
			out.Index(i).Set(item)
		}
		return out, nil
	}
	if !assignable(v.Type(), to) {
		return reflect.Value{}, fmt.Errorf("notation: a %v cannot be a %v", v.Type(), to)
	}
	if to.Kind() == reflect.Interface || v.Type().AssignableTo(to) {
		return v, nil
	}
	if family(to.Kind()) == 2 && reflect.Zero(to).OverflowInt(v.Int()) {
		return reflect.Value{}, fmt.Errorf("notation: %d does not fit a %v", v.Int(), to)
	}
	return v.Convert(to), nil
}
