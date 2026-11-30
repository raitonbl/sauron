package plugin

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

func (r *grpcRegistry) variablePrefix(envPrefix, alias string) string {
	return envPrefix + "_PLUGIN_" + variableSegment(alias) + "_"
}

type settingOwner struct {
	alias string
	path  string
}

// refusedPaths have a variable that is set but refused, so they are not also reported missing.
type pluginVariables struct {
	textByPath   map[string]string
	refusedPaths []string
}

// A variable two settings share fails, set or not, and so does a set variable that names none;
// neither is used.
func (r *grpcRegistry) indexEnvironment(envPrefix string, schemas map[string]extension.Schema, environ map[string]string) (map[string]pluginVariables, error) {
	owners := map[string][]settingOwner{}
	for _, alias := range slices.Sorted(maps.Keys(schemas)) {
		prefix := r.variablePrefix(envPrefix, alias)
		for _, path := range leafPaths(schemas[alias], "") {
			variable := prefix + variableSegment(path)
			owners[variable] = append(owners[variable], settingOwner{alias: alias, path: path})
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
			r.assignOrRefuse(out, owner, environ[variable])
		}
	}
	return out, errors.Join(errs...)
}

func (r *grpcRegistry) assignOrRefuse(out map[string]pluginVariables, owner []settingOwner, text string) {
	for _, l := range owner {
		v := out[l.alias]
		if len(owner) > 1 {
			v.refusedPaths = append(v.refusedPaths, l.path)
		} else {
			if v.textByPath == nil {
				v.textByPath = map[string]string{}
			}
			v.textByPath[l.path] = text
		}
		out[l.alias] = v
	}
}

func (r *grpcRegistry) collision(variable string, shared []settingOwner) error {
	names := make([]string, 0, len(shared))
	for _, l := range shared {
		names = append(names, fmt.Sprintf("plugin %q attribute %s", l.alias, l.path))
	}
	last := len(names) - 1
	return fmt.Errorf("%s names %s and %s", variable, strings.Join(names[:last], ", "), names[last])
}

// Lossy, so two settings may share a variable: indexEnvironment refuses that.
func variableSegment(s string) string {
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

func leafPaths(schema extension.Schema, parent string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(schema)) {
		path := dottedPath(parent, name)
		if a := schema[name]; a.Type == extension.TypeObject {
			out = append(out, leafPaths(a.Attributes, path)...)
		} else {
			out = append(out, path)
		}
	}
	return out
}

func dottedPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}
