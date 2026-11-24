package step

import (
	"encoding"
	"fmt"
	"reflect"
)

// Assignable reports whether a value of type from can be given to a parameter of type to:
// the same type, an interface it implements, a basic type of the same kind family, such
// as int64 to int, or, from a string, a type that it or its pointer unmarshals as text,
// such as a Glob. A defined type other than from, such as a named string, takes a value
// only in that last way, and a time.Duration goes only to itself.
func Assignable(from, to reflect.Type) bool {
	switch {
	case to.Kind() == reflect.Interface:
		return from.Implements(to)
	case from.AssignableTo(to):
		return true
	case from.Kind() == reflect.String && unmarshalsText(to):
		return true
	case from == typeOfDuration || to == typeOfDuration:
		return false
	case from.Kind() == reflect.Slice && to.Kind() == reflect.Slice:
		return Assignable(from.Elem(), to.Elem())
	case to.PkgPath() != "":
		return false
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

// Convert gives v to a parameter of type to, under the rules of Assignable. An int that
// does not fit fails, and so does each item of a list, such as a decoded []any. A string
// given to a type that unmarshals text, such as a Glob or a *regexp.Regexp, fails as
// that type's UnmarshalText does.
func Convert(v any, to reflect.Type) (reflect.Value, error) {
	return convert(reflect.ValueOf(v), to)
}

var typeOfTextUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()

// unmarshalsText reports whether to, or its pointer, is a TextUnmarshaler.
func unmarshalsText(to reflect.Type) bool {
	_, ok := textTarget(to)
	return ok
}

// textTarget is the type whose pointer unmarshals the text of a value of type to: to's
// element when to is such a pointer, else to; ok is false when neither is one.
func textTarget(to reflect.Type) (_ reflect.Type, ok bool) {
	switch {
	case to.Kind() == reflect.Pointer && to.Implements(typeOfTextUnmarshaler):
		return to.Elem(), true
	case to.Kind() != reflect.Interface && reflect.PointerTo(to).Implements(typeOfTextUnmarshaler):
		return to, true
	default:
		return nil, false
	}
}

// fromText unmarshals s into a new value of type to, when to or *to is a
// TextUnmarshaler; the value is invalid, with no error, otherwise.
func fromText(s string, to reflect.Type) (reflect.Value, error) {
	t, ok := textTarget(to)
	if !ok {
		return reflect.Value{}, nil
	}
	p := reflect.New(t)
	if err := p.Interface().(encoding.TextUnmarshaler).UnmarshalText([]byte(s)); err != nil {
		return reflect.Value{}, fmt.Errorf("step: %q is not a %v: %w", s, to, err)
	}
	if t == to {
		return p.Elem(), nil
	}
	return p, nil
}

func convert(v reflect.Value, to reflect.Type) (reflect.Value, error) {
	if v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	if !v.IsValid() {
		return reflect.Value{}, fmt.Errorf("step: no value for a %v", to)
	}
	if v.Kind() == reflect.String && !v.Type().AssignableTo(to) {
		if out, err := fromText(v.String(), to); err != nil || out.IsValid() {
			return out, err
		}
	}
	if v.Kind() == reflect.Slice && to.Kind() == reflect.Slice && !v.Type().AssignableTo(to) {
		return convertList(v, to)
	}
	if !Assignable(v.Type(), to) {
		return reflect.Value{}, fmt.Errorf("step: a %v cannot be a %v", v.Type(), to)
	}
	if to.Kind() == reflect.Interface || v.Type().AssignableTo(to) {
		return v, nil
	}
	if family(to.Kind()) == 2 && reflect.Zero(to).OverflowInt(v.Int()) {
		return reflect.Value{}, fmt.Errorf("step: %d does not fit a %v", v.Int(), to)
	}
	return v.Convert(to), nil
}

func convertList(v reflect.Value, to reflect.Type) (reflect.Value, error) {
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
