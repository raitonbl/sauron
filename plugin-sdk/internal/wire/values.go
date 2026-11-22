package wire

import (
	"errors"
	"fmt"
	"maps"

	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// errNoValues is a change to a nil *Values: one Hecate did not send.
var errNoValues = errors.New("wire: no values: the request did not come from Hecate")

// Values are the shared values an operation receives: the scenario's, as they stood
// when the step called it. It records every Set and Unset, in order, and they reach
// Hecate ahead of the Changes of the operation's response. A nil *Values has no value
// and refuses changes.
type Values struct {
	values map[string]any
	made   []Change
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
		return fmt.Errorf("%w: %q", step.ErrNoValue, key)
	}
	return step.Assign(key, value, out)
}

func (v *Values) Set(key string, value any) error {
	if v == nil {
		return errNoValues
	}
	value, err := step.Normalize(key, value)
	if err != nil {
		return err
	}
	if v.values == nil {
		v.values = map[string]any{}
	}
	v.values[key] = value
	v.made = append(v.made, Change{Key: key, Value: value, Action: ActionSet})
	return nil
}

func (v *Values) Unset(key string) error {
	if v == nil {
		return errNoValues
	}
	delete(v.values, key)
	v.made = append(v.made, Change{Key: key, Action: ActionUnset})
	return nil
}

func (v *Values) Snapshot() map[string]any {
	if v == nil {
		return map[string]any{}
	}
	return maps.Clone(v.values)
}

// changes are the Sets and Unsets made so far, in order.
func (v *Values) changes() []Change {
	if v == nil {
		return nil
	}
	return v.made
}
