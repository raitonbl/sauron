package config

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/viper"
)

// Load decodes the Configuration from, by increasing precedence: the defaults, the
// optional configuration file read from fs (its spec), <envPrefix>_* environment variables
// (execution.scenario_timeout ⇒ SAURON_EXECUTION_SCENARIO_TIMEOUT) and key=value overrides, and
// selects the engine the scenarios run on. It checks the structure only: what a
// command needs beyond it, such as credentials, is Require's.
// Viper is an implementation detail and never leaves this package.
func Load(fs afero.Fs, envPrefix string, opts ...Option) (Configuration, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	v := viper.New()
	v.SetFs(fs)
	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()
	for key, value := range defaults {
		v.SetDefault(key, value)
	}
	v.SetDefault("home", "~/."+strings.ToLower(envPrefix))
	if o.file != "" {
		if err := mergeFile(v, fs, o.file); err != nil {
			return Configuration{}, err
		}
	}
	defaultServerKeys(v)
	for _, override := range o.overrides {
		key, value, ok := strings.Cut(override, "=")
		if !ok || key == "" {
			return Configuration{}, fmt.Errorf("config: override %q is not key=value", override)
		}
		v.Set(key, value)
	}
	if v.InConfig("parameters") {
		return Configuration{}, fmt.Errorf("%w: parameters belong to a run: give them with --parameter or %s_PARAMETER_<NAME>", ErrInvalid, envPrefix)
	}
	var cfg Configuration
	if err := v.Unmarshal(&cfg, viper.DecodeHook(textHooks)); err != nil {
		return Configuration{}, fmt.Errorf("config: decode: %w", err)
	}
	home, err := expandHome(cfg.Home)
	if err != nil {
		return Configuration{}, err
	}
	cfg.Home = home
	if err := cfg.validate(fs, envPrefix); err != nil {
		return Configuration{}, err
	}
	name, err := cfg.selectEngine(o.engine)
	if err != nil {
		return Configuration{}, err
	}
	cfg.EngineName = name
	if cfg.Parameters, err = parameters(envPrefix, os.Environ(), o.parameters); err != nil {
		return Configuration{}, err
	}
	return cfg, nil
}

// defaultServerKeys gives every server already declared its serverKeys, so the
// environment can fill them.
func defaultServerKeys(v *viper.Viper) {
	for name := range v.GetStringMap("http.servers") {
		for _, key := range serverKeys {
			v.SetDefault("http.servers."+name+"."+key, "")
		}
	}
}

// The header every configuration file opens with: the file is the spec of a Configuration.
const (
	APIVersion        = "sauron.delfimarime.github.io/v1alpha1"
	ConfigurationKind = "Configuration"
)

// mergeFile reads the configuration file at path from fs, checks its header and
// merges its spec into v. Everything in the file but the header is under spec; the
// environment and the overrides address the same keys without that level.
func mergeFile(v *viper.Viper, fs afero.Fs, path string) error {
	spec, err := readSpec(fs, path)
	if err != nil {
		return err
	}
	if err := v.MergeConfigMap(spec); err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}
	return nil
}

func readSpec(fs afero.Fs, path string) (map[string]any, error) {
	v := viper.New()
	v.SetFs(fs)
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	if got := v.GetString("apiVersion"); got != APIVersion {
		return nil, fmt.Errorf("%w: %s: apiVersion %q is not %s", ErrInvalid, path, got, APIVersion)
	}
	if got := v.GetString("kind"); got != ConfigurationKind {
		return nil, fmt.Errorf("%w: %s: kind %q is not %s", ErrInvalid, path, got, ConfigurationKind)
	}
	for _, key := range slices.Sorted(maps.Keys(v.AllSettings())) {
		if key != "apiversion" && key != "kind" && key != "spec" {
			return nil, fmt.Errorf("%w: %s: %s is not apiVersion, kind or spec: every setting goes under spec", ErrInvalid, path, key)
		}
	}
	switch spec := v.Get("spec").(type) {
	case nil:
		return nil, nil
	case map[string]any:
		if err := checkSpec(spec); err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, path, err)
		}
		return spec, nil
	default:
		return nil, fmt.Errorf("%w: %s: spec is not a mapping", ErrInvalid, path)
	}
}

var parameterName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// parameters are the test parameters of environ's <envPrefix>_PARAMETER_<NAME>
// variables, named in lower case, then of given, name=value, which win.
func parameters(envPrefix string, environ, given []string) (map[string]string, error) {
	out := map[string]string{}
	prefix := envPrefix + "_PARAMETER_"
	for _, kv := range environ {
		key, value, _ := strings.Cut(kv, "=")
		if name, ok := strings.CutPrefix(key, prefix); ok && name != "" {
			out[strings.ToLower(name)] = value
		}
	}
	for _, p := range given {
		name, value, ok := strings.Cut(p, "=")
		if !ok || !parameterName.MatchString(name) {
			return nil, fmt.Errorf("%w: parameter %q is not name=value, with a name of letters, digits and underscores", ErrInvalid, p)
		}
		out[name] = value
	}
	return out, nil
}

// expandHome replaces a leading ~ with the user's home directory.
func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("config: home %q: %w", path, err)
	}
	return filepath.Join(user, strings.TrimPrefix(path, "~")), nil
}
