package scenario

import (
	"fmt"
	"reflect"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// Assign stores value, the one kept under key, in out, a pointer to the type wanted,
// as Values.Get does. A list is copied.
func Assign(key string, value, out any) error {
	p := reflect.ValueOf(out)
	if p.Kind() != reflect.Pointer || p.IsNil() {
		return fmt.Errorf("scenario: value %q: %T is not a pointer", key, out)
	}
	c, err := notation.Convert(value, p.Elem().Type())
	if err != nil {
		return fmt.Errorf("scenario: value %q: %w", key, err)
	}
	p.Elem().Set(clone(c))
	return nil
}

// Normalize returns value as Values keep it under key, as Values.Set does: key must
// pass ValidKey and value must be a placeholder's value. A list is copied.
func Normalize(key string, value any) (any, error) {
	if err := ValidKey(key); err != nil {
		return nil, err
	}
	v, err := notation.Value(value)
	if err != nil {
		return nil, fmt.Errorf("scenario: value %q: %w", key, err)
	}
	return clone(reflect.ValueOf(v)).Interface(), nil
}

func clone(v reflect.Value) reflect.Value {
	if v.Kind() != reflect.Slice || v.IsNil() {
		return v
	}
	out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
	reflect.Copy(out, v)
	return out
}
