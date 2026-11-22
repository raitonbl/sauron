package extension

import (
	"fmt"
	"maps"
	"reflect"

	"github.com/delfimarime/hecate/cli/pkg/kit/notation"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// Values are the shared values an operation receives: the scenario's, as they stood
// when the step called it. It records every Set and Unset, in order, as the Changes of
// its response. A nil *Values has no value and refuses changes.
type Values struct {
	values  map[string]any
	changes []Change
}

// NewValues returns Values holding a copy of values.
func NewValues(values map[string]any) *Values {
	return &Values{values: maps.Clone(values)}
}

func (v *Values) Get(key string, out any) error {
	var value any
	ok := false
	if v != nil {
		value, ok = v.values[key]
	}
	if !ok {
		return fmt.Errorf("%w: %q", plugin.ErrNoValue, key)
	}
	p := reflect.ValueOf(out)
	if p.Kind() != reflect.Pointer || p.IsNil() {
		return fmt.Errorf("extension: value %q: %T is not a pointer", key, out)
	}
	c, err := notation.Convert(value, p.Elem().Type())
	if err != nil {
		return fmt.Errorf("extension: value %q: %w", key, err)
	}
	p.Elem().Set(c)
	return nil
}

func (v *Values) Set(key string, value any) error {
	if v == nil {
		return plugin.ErrStateSealed
	}
	if err := plugin.ValidKey(key); err != nil {
		return err //nolint:wrapcheck // names the key
	}
	value, err := notation.Value(value)
	if err != nil {
		return fmt.Errorf("extension: value %q: %w", key, err)
	}
	if v.values == nil {
		v.values = map[string]any{}
	}
	v.values[key] = value
	v.changes = append(v.changes, Change{Key: key, Value: value, Action: ActionSet})
	return nil
}

func (v *Values) Unset(key string) error {
	if v == nil {
		return plugin.ErrStateSealed
	}
	delete(v.values, key)
	v.changes = append(v.changes, Change{Key: key, Action: ActionUnset})
	return nil
}

func (v *Values) Snapshot() (map[string]any, error) {
	if v == nil {
		return map[string]any{}, nil
	}
	return maps.Clone(v.values), nil
}

// Changes are the Sets and Unsets made so far, in order.
func (v *Values) Changes() []Change {
	if v == nil {
		return nil
	}
	return v.changes
}
