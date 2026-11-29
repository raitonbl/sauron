package plugin

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

// variablePrefix starts the variable of each of the plugin's settings, which ends with its
// normalized dotted path.
func (r *grpcRegistry) variablePrefix(envPrefix, alias string) string {
	return envPrefix + "_PLUGIN_" + normalize(alias) + "_"
}

type leaf struct {
	alias string
	path  string
}

// pluginVariables are one plugin's set variables: the text of each by the dotted path it
// names, and the paths whose variable is set but refused, so not also missing.
type pluginVariables struct {
	text    map[string]string
	refused []string
}

// indexEnvironment returns, by plugin, its set variables, each naming a scalar or a list,
// never an object. A variable two settings share fails, set or not, and so does a set
// variable that names none; neither is used.
func (r *grpcRegistry) indexEnvironment(envPrefix string, schemas map[string]extension.Schema, environ map[string]string) (map[string]pluginVariables, error) {
	owners := map[string][]leaf{}
	for _, alias := range slices.Sorted(maps.Keys(schemas)) {
		prefix := r.variablePrefix(envPrefix, alias)
		for _, path := range leaves(schemas[alias], "") {
			variable := prefix + normalize(path)
			owners[variable] = append(owners[variable], leaf{alias: alias, path: path})
		}
	}
	var errs []error
	for _, variable := range slices.Sorted(maps.Keys(owners)) {
		if shared := owners[variable]; len(shared) > 1 {
			errs = append(errs, r.collision(variable, shared))
		}
	}
	out := map[string]pluginVariables{}
	for _, variable := range slices.Sorted(maps.Keys(environ)) {
		if owner := owners[variable]; len(owner) == 0 {
			errs = append(errs, fmt.Errorf("%s: names no setting of a configured plugin", variable))
		} else {
			r.assign(out, owner, environ[variable])
		}
	}
	return out, errors.Join(errs...)
}

// assign gives text to the one setting owner names, or refuses it to every one.
func (r *grpcRegistry) assign(out map[string]pluginVariables, owner []leaf, text string) {
	for _, l := range owner {
		v := out[l.alias]
		if len(owner) > 1 {
			v.refused = append(v.refused, l.path)
		} else {
			if v.text == nil {
				v.text = map[string]string{}
			}
			v.text[l.path] = text
		}
		out[l.alias] = v
	}
}

func (r *grpcRegistry) collision(variable string, shared []leaf) error {
	names := make([]string, 0, len(shared))
	for _, l := range shared {
		names = append(names, fmt.Sprintf("plugin %q attribute %s", l.alias, l.path))
	}
	last := len(names) - 1
	return fmt.Errorf("%s names %s and %s", variable, strings.Join(names[:last], ", "), names[last])
}

// normalize reads ".", "-", "_" and anything else outside A-Z and 0-9 as "_", so two
// settings may share a variable: indexEnvironment refuses that.
func normalize(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '_'
		}
	}, s)
}

func leaves(schema extension.Schema, parent string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(schema)) {
		path := join(parent, name)
		if a := schema[name]; a.Type == extension.TypeObject {
			out = append(out, leaves(a.Attributes, path)...)
		} else {
			out = append(out, path)
		}
	}
	return out
}

func join(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}
