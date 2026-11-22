package config

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/go-viper/mapstructure/v2"
)

// checkSpec refuses what a configuration file's spec says in another type than its field
// declares: a scalar for a list, text for a number or a boolean, a number for text, a
// fraction for an integer, a mapping for a list, nothing at all for a value. The
// environment and the overrides are text by nature and are parsed to the field's type
// when the configuration is decoded, so they never pass through here.
func checkSpec(spec map[string]any) error {
	if err := checkDefinitions(spec["types"]); err != nil {
		return err
	}
	if err := checkValues(nil, spec); err != nil {
		return err
	}
	var decoded Configuration
	d, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result:     &decoded,
		DecodeHook: mapstructure.ComposeDecodeHookFunc(durationText, wholeNumbers),
	})
	if err != nil {
		return fmt.Errorf("decoder: %w", err)
	}
	if err := d.Decode(spec); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}

// checkDefinitions refuses a type declared without a definition, which decoding would
// drop with its key.
func checkDefinitions(types any) error {
	m, _ := types.(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(m)) {
		if def, ok := m[name].(map[string]any); m[name] == nil || ok && len(def) == 0 {
			return fmt.Errorf("type %q has no definition", name)
		}
	}
	return nil
}

// checkValues refuses a key with no value, named by its path in lower case, as the
// configuration reader holds every key. The settings of a plugin are its own and may
// hold any value.
func checkValues(path []string, v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	for _, key := range slices.Sorted(maps.Keys(m)) {
		at := append(slices.Clone(path), key)
		if m[key] == nil {
			return fmt.Errorf("%s has no value", strings.Join(at, "."))
		}
		if len(at) == 3 && at[0] == "plugins" && key == "settings" {
			continue
		}
		if err := checkValues(at, m[key]); err != nil {
			return err
		}
	}
	return nil
}

// durationText accepts a duration written as text, such as 30m, and no number, which
// decoding would read as nanoseconds.
func durationText(_, to reflect.Type, data any) (any, error) {
	if to != reflect.TypeFor[time.Duration]() {
		return data, nil
	}
	text, ok := data.(string)
	if !ok {
		return nil, fmt.Errorf("expected a duration written as text, such as 30m, got %v", data)
	}
	d, err := time.ParseDuration(text)
	if err != nil {
		return nil, fmt.Errorf("duration: %w", err)
	}
	return d, nil
}

// wholeNumbers refuses a fraction where an integer goes, which decoding would truncate.
func wholeNumbers(_, to reflect.Type, data any) (any, error) {
	for to.Kind() == reflect.Pointer {
		to = to.Elem()
	}
	switch to.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if f, ok := data.(float64); ok && f != math.Trunc(f) {
			return nil, fmt.Errorf("%v is not an integer", f)
		}
	}
	return data, nil
}
