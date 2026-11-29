package plugin

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

// pluginSettings are one plugin's settings, as the configuration and the environment
// give them.
type pluginSettings struct {
	variablePrefix string
	schema         extension.Schema
	configured     map[string]any
	// environment is the text of each set variable, by the dotted path it names.
	environment map[string]string
	// refused are the paths whose variable is set but refused: it names another
	// setting too.
	refused []string
	// credentials is false when the plugin is not configured: a required sensitive
	// setting may then be absent.
	credentials bool
}

// resolvedSettings hold every sensitive value met, a refused one included, so that the
// caller masks them before it prints a diagnostic. A diagnostic never holds a value,
// only names and types: a secret under a wrong key must not be printed.
type resolvedSettings struct {
	values      map[string]any
	secrets     []string
	diagnostics []error
}

type diagnostic struct {
	path string
	err  error
}

type resolution struct {
	pluginSettings
	secrets     []string
	diagnostics []diagnostic
	reported    map[string]bool
}

// resolve checks the configured settings against the schema, lays the environment's
// values over them and checks the required ones. The diagnostics are in path order.
func (s pluginSettings) resolve() resolvedSettings {
	r := &resolution{pluginSettings: s, reported: map[string]bool{}}
	for _, path := range s.refused {
		r.reported[path] = true
	}
	values := r.check(s.schema, s.configured, "")
	r.overlay(values)
	r.require(s.schema, values, "")
	slices.SortStableFunc(r.diagnostics, func(a, b diagnostic) int { return cmp.Compare(a.path, b.path) })
	out := resolvedSettings{values: values, secrets: r.secrets}
	for _, d := range r.diagnostics {
		out.diagnostics = append(out.diagnostics, d.err)
	}
	return out
}

func (r *resolution) check(schema extension.Schema, values map[string]any, parent string) map[string]any {
	out := make(map[string]any, len(values))
	for _, name := range slices.Sorted(maps.Keys(values)) {
		path, value := join(parent, name), values[name]
		a, ok := schema[name]
		switch {
		case !ok:
			r.report(path, path, "unknown attribute")
		case a.Sensitive:
			r.secret(value)
			r.report(path, path, "is sensitive: set "+r.variablePrefix+normalize(path))
		case a.Type == extension.TypeObject:
			if m, ok := value.(map[string]any); ok {
				out[name] = r.check(a.Attributes, m, path)
			} else {
				r.mismatch(path, a.Type, value)
			}
		case a.Type == extension.TypeStringList:
			if list, ok := r.list(path, value); ok {
				out[name] = list
			}
		default:
			if v, ok := r.scalar(a.Type, value); ok {
				out[name] = v
			} else {
				r.mismatch(path, a.Type, value)
			}
		}
	}
	return out
}

func (r *resolution) list(path string, value any) ([]any, bool) {
	items, ok := value.([]any)
	if !ok {
		r.mismatch(path, extension.TypeStringList, value)
		return nil, false
	}
	valid := true
	for i, item := range items {
		if _, ok := item.(string); !ok {
			r.mismatch(fmt.Sprintf("%s[%d]", path, i), extension.TypeString, item)
			valid = false
		}
	}
	// A list with a refused item is not also required.
	r.reported[path] = r.reported[path] || !valid
	return items, valid
}

// overlay sets each environment value at its path, creating the objects above it.
func (r *resolution) overlay(values map[string]any) {
	for _, path := range slices.Sorted(maps.Keys(r.environment)) {
		variable, text := r.variablePrefix+normalize(path), r.environment[path]
		a := attributeAt(r.schema, path)
		if a.Sensitive {
			r.secrets = append(r.secrets, text)
		}
		if a.Type == extension.TypeStringList {
			r.report(path, variable, path+" is a list: set it in the configuration file")
			continue
		}
		v, ok := r.parse(a.Type, text)
		if !ok {
			r.report(path, variable, "not "+a.Type.String())
			continue
		}
		r.setAt(values, path, v)
	}
}

// require checks the members of a present object, and of an absent required one, which
// it creates empty: the configuration cannot hold an empty object, which viper drops, or
// a sensitive member.
func (r *resolution) require(schema extension.Schema, values map[string]any, parent string) {
	for _, name := range slices.Sorted(maps.Keys(schema)) {
		path, a := join(parent, name), schema[name]
		value, present := values[name]
		if !present && a.Type == extension.TypeObject && a.Required && !r.reported[path] {
			value, present = map[string]any{}, true
			values[name] = value
		}
		switch {
		case present && a.Type == extension.TypeObject:
			members, _ := value.(map[string]any)
			r.require(a.Attributes, members, path)
		case present, r.reported[path], !a.Required, a.Sensitive && !r.credentials:
		default:
			r.report(path, path, "is required")
		}
	}
}

// report records path's diagnostic under key, the path itself or the variable that set it.
func (r *resolution) report(path, key, reason string) {
	r.reported[path] = true
	r.diagnostics = append(r.diagnostics, diagnostic{path: path, err: &extension.SettingError{Key: key, Err: errors.New(reason)}})
}

func (r *resolution) mismatch(path string, want extension.AttributeType, value any) {
	r.report(path, path, "expected "+want.String()+", got "+r.describe(value))
}

func (r *resolution) secret(value any) {
	switch value.(type) {
	case nil, map[string]any, []any:
	default:
		r.secrets = append(r.secrets, fmt.Sprint(value))
	}
}

// scalar is value as the declared scalar type: any Go number is a number, and text is
// parsed, whatever its source, since --set and the environment give only text.
func (r *resolution) scalar(t extension.AttributeType, value any) (any, bool) {
	if text, ok := value.(string); ok {
		return r.parse(t, text)
	}
	switch t {
	case extension.TypeNumber:
		return number(value)
	case extension.TypeBool:
		b, ok := value.(bool)
		return b, ok
	default:
		return nil, false
	}
}

// parse reads text as the declared scalar type, for the configuration and the
// environment alike.
func (r *resolution) parse(t extension.AttributeType, text string) (any, bool) {
	switch t {
	case extension.TypeNumber:
		f, err := strconv.ParseFloat(text, 64)
		return f, err == nil
	case extension.TypeBool:
		b, err := strconv.ParseBool(text)
		return b, err == nil
	default:
		return text, true
	}
}

func (r *resolution) describe(value any) string {
	switch value.(type) {
	case nil:
		return "no value"
	case string:
		return extension.TypeString.String()
	case bool:
		return extension.TypeBool.String()
	case map[string]any:
		return extension.TypeObject.String()
	case []any:
		return "a list"
	}
	if _, ok := number(value); ok {
		return extension.TypeNumber.String()
	}
	return fmt.Sprintf("a %T", value)
}

func (r *resolution) setAt(values map[string]any, path string, v any) {
	names := strings.Split(path, ".")
	for _, name := range names[:len(names)-1] {
		child, ok := values[name].(map[string]any)
		if !ok {
			child = map[string]any{}
			values[name] = child
		}
		values = child
	}
	values[names[len(names)-1]] = v
}

func number(value any) (float64, bool) {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(v.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return float64(v.Uint()), true
	case reflect.Float32, reflect.Float64:
		return v.Float(), true
	default:
		return 0, false
	}
}

// attributeAt is the attribute at a dotted path the schema declares; a name holds no dot.
func attributeAt(schema extension.Schema, path string) extension.Attribute {
	names := strings.Split(path, ".")
	for _, name := range names[:len(names)-1] {
		schema = schema[name].Attributes
	}
	return schema[names[len(names)-1]]
}
