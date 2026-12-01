package config

import (
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Key struct {
	Path    string `json:"path"              yaml:"path"`
	Type    string `json:"type"              yaml:"type"`
	Default any    `json:"default,omitempty" yaml:"default,omitempty"`
	Env     string `json:"env,omitempty"     yaml:"env,omitempty"`
	Secret  bool   `json:"secret,omitempty"  yaml:"secret,omitempty"`
}

// Every key a file can set, by path, as Configuration's mapstructure tags name them; <name> stands for
// a map's entry. It reads no file and no variable: a default is the declared one, and a secret has none.
func Keys(envPrefix string) []Key {
	values := maps.Clone(defaults)
	values["home"] = homeDefault(envPrefix)
	values["web.work_directory"] = homeDefault(envPrefix) + "/collections"
	// The build machine's own would make the keys differ between machines.
	values["registries.container.platform"] = platformDefault("<host arch>")
	keys := appendKeys(nil, reflect.TypeFor[Configuration](), "")
	for i, k := range keys {
		if !k.Secret && !isEmptyDefault(values[k.Path]) {
			keys[i].Default = values[k.Path]
		}
		keys[i].Env = envOf(envPrefix, k)
	}
	slices.SortFunc(keys, func(a, b Key) int { return strings.Compare(a.Path, b.Path) })
	return keys
}

var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_<>]*$`)

func appendKeys(keys []Key, t reflect.Type, prefix string) []Key {
	for f := range t.Fields() {
		name, opt, _ := strings.Cut(f.Tag.Get("mapstructure"), ",")
		switch {
		case name == "-" || opt == "remain":
		case opt == "squash":
			keys = appendKeys(keys, f.Type, prefix)
		default:
			keys = appendField(keys, f, strings.TrimPrefix(prefix+"."+name, "."))
		}
	}
	return keys
}

func appendField(keys []Key, f reflect.StructField, path string) []Key {
	if typ, ok := keyType(f.Type); ok {
		return append(keys, Key{Path: path, Type: typ, Secret: f.Tag.Get("secret") == "true"})
	}
	if f.Type.Kind() == reflect.Map {
		return appendKeys(keys, f.Type.Elem(), path+".<name>")
	}
	return appendKeys(keys, f.Type, path)
}

// Duration and Size are matched before their kind, which is int64. A map of structs and a struct are
// not leaves.
func keyType(t reflect.Type) (string, bool) {
	switch t {
	case reflect.TypeFor[time.Duration]():
		return "duration", true
	case reflect.TypeFor[Size]():
		return "size", true
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.String:
		return "string", true
	case reflect.Bool:
		return "boolean", true
	case reflect.Int, reflect.Int64:
		return "integer", true
	case reflect.Float64:
		return "number", true
	case reflect.Slice:
		return "list", true
	case reflect.Map:
		return "object", t.Elem().Kind() != reflect.Struct
	default:
		return "", false
	}
}

func isEmptyDefault(value any) bool {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Invalid:
		return true
	case reflect.String, reflect.Slice:
		return v.Len() == 0
	default:
		return false
	}
}

func envOf(envPrefix string, k Key) string {
	if k.Type == "object" {
		return ""
	}
	name := envPrefix + "_" + strings.ToUpper(envKeyReplacer.Replace(k.Path))
	if !envName.MatchString(name) {
		return ""
	}
	return name
}
