package config

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeys(t *testing.T) {
	tests := []struct {
		name string
		want Key
	}{
		{name: "a duration with its default", want: Key{Path: "execution.scenario_timeout", Type: "duration", Default: "30m", Env: "SAURON_EXECUTION_SCENARIO_TIMEOUT"}},
		{name: "a secret has no default", want: Key{Path: "repository.token", Type: "string", Env: "SAURON_REPOSITORY_TOKEN", Secret: true}},
		{name: "a map of structs adds a name", want: Key{Path: "engines.<name>.url", Type: "string", Env: "SAURON_ENGINES_<NAME>_URL"}},
		{name: "a name no variable can carry has no env", want: Key{Path: "engines.<name>.$ref", Type: "string"}},
		{name: "the platform does not depend on the build machine", want: Key{Path: "registries.container.platform", Type: "string", Default: "linux/<host arch>", Env: "SAURON_REGISTRIES_CONTAINER_PLATFORM"}},
		{name: "records kept", want: Key{Path: "web.execution_cache.number_of_records", Type: "integer", Default: 10, Env: "SAURON_WEB_EXECUTION_CACHE_NUMBER_OF_RECORDS"}},
		{name: "duration kept", want: Key{Path: "web.execution_cache.maximum_duration", Type: "duration", Default: "72h", Env: "SAURON_WEB_EXECUTION_CACHE_MAXIMUM_DURATION"}},
		{name: "an empty list has no default", want: Key{Path: "http.proxy.no_proxy", Type: "list", Env: "SAURON_HTTP_PROXY_NO_PROXY"}},
		{name: "a squashed struct adds no segment", want: Key{Path: "http.download.max_attempts", Type: "integer", Default: 3, Env: "SAURON_HTTP_DOWNLOAD_MAX_ATTEMPTS"}},
		{name: "a size", want: Key{Path: "http.download.max_size", Type: "size", Default: "1GiB", Env: "SAURON_HTTP_DOWNLOAD_MAX_SIZE"}},
		{name: "a false default is kept", want: Key{Path: "http.tls.insecure_skip_verify", Type: "boolean", Default: false, Env: "SAURON_HTTP_TLS_INSECURE_SKIP_VERIFY"}},
		{name: "a map of anything is one object, with no env", want: Key{Path: "plugins.<name>.settings", Type: "object"}},
		{name: "a pointer to a float is a number", want: Key{Path: "types.<name>.minimum", Type: "number", Env: "SAURON_TYPES_<NAME>_MINIMUM"}},
		{name: "a pointer to an int is an integer", want: Key{Path: "types.<name>.minLength", Type: "integer", Env: "SAURON_TYPES_<NAME>_MINLENGTH"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			envPrefix := "SAURON"

			// Act
			keys := Keys(envPrefix)

			// Assert
			i := slices.IndexFunc(keys, func(k Key) bool { return k.Path == tt.want.Path })
			require.GreaterOrEqual(t, i, 0, "no key %s", tt.want.Path)
			assert.Equal(t, tt.want, keys[i])
		})
	}
}

func TestKeysLeaveOutWhatNoFileSets(t *testing.T) {
	tests := []struct {
		name    string
		segment string
	}{
		{name: "parameters", segment: "parameters"},
		{name: "concurrency", segment: "concurrency"},
		{name: "the engine's name", segment: "enginename"},
		{name: "the environment's prefix", segment: "envprefix"},
		{name: "the plugins' environment", segment: "pluginenvironment"},
		{name: "the host's files", segment: "hostfiles"},
		{name: "a map of the keys left over", segment: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			envPrefix := "SAURON"

			// Act
			keys := Keys(envPrefix)

			// Assert
			for _, k := range keys {
				assert.NotContains(t, strings.Split(strings.ToLower(k.Path), "."), tt.segment, k.Path)
			}
		})
	}
}

func TestKeysCoverTheDefaults(t *testing.T) {
	// Arrange
	envPrefix := "SAURON"

	// Act
	keys := Keys(envPrefix)

	// Assert
	var paths, fixed []string
	for _, k := range keys {
		paths = append(paths, k.Path)
		if !strings.Contains(k.Path, "<name>") && k.Type != "object" {
			fixed = append(fixed, k.Path)
		}
	}
	assert.Subset(t, paths, slices.Collect(maps.Keys(defaults)), "every default is a key")
	assert.ElementsMatch(t, slices.Collect(maps.Keys(defaults)), fixed, "every fixed key has a default")
}

func TestKeysSecretsAreWhatTheMaskHides(t *testing.T) {
	// Arrange
	var cfg Configuration
	setEveryStringToItsPath(reflect.ValueOf(&cfg).Elem(), "")
	mask := NewSecretMask(cfg)

	// Act
	keys := Keys("SAURON")

	// Assert
	var secrets, masked []string
	for _, k := range keys {
		value := strings.ReplaceAll(k.Path, "<name>", "x")
		if k.Secret {
			secrets = append(secrets, value)
		}
		if mask.Mask(value) == "***" {
			masked = append(masked, value)
		}
	}
	assert.Len(t, secrets, 6)
	assert.ElementsMatch(t, secrets, masked)
}

func TestKeysAreSorted(t *testing.T) {
	// Arrange
	envPrefix := "SAURON"

	// Act
	keys := Keys(envPrefix)

	// Assert
	for i := 1; i < len(keys); i++ {
		assert.Less(t, keys[i-1].Path, keys[i].Path)
	}
}

// Sets every string a file can set to its own path, with one entry x in each map of structs.
func setEveryStringToItsPath(v reflect.Value, prefix string) {
	for f, field := range v.Fields() {
		name, opt, _ := strings.Cut(f.Tag.Get("mapstructure"), ",")
		if name == "-" || opt == "remain" {
			continue
		}
		path := prefix
		if name != "" {
			path = strings.TrimPrefix(prefix+"."+name, ".")
		}
		switch field.Kind() {
		case reflect.String:
			field.SetString(path)
		case reflect.Struct:
			setEveryStringToItsPath(field, path)
		case reflect.Map:
			if field.Type().Elem().Kind() == reflect.Struct {
				entry := reflect.New(field.Type().Elem()).Elem()
				setEveryStringToItsPath(entry, path+".x")
				field.Set(reflect.MakeMap(field.Type()))
				field.SetMapIndex(reflect.ValueOf("x"), entry)
			}
		default:
		}
	}
}
