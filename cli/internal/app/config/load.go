package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/viper"
)

// load decodes the Configuration from, by increasing precedence: the defaults, the
// optional configuration file read from fs, <envPrefix>_* environment variables
// (execution.scenario_timeout ⇒ HECATE_EXECUTION_SCENARIO_TIMEOUT) and key=value overrides, and
// selects the engine the scenarios run on.
// Viper is an implementation detail and never leaves this package.
func load(fs afero.Fs, envPrefix string, opts ...Option) (Configuration, error) {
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
		v.SetConfigFile(o.file)
		if err := v.ReadInConfig(); err != nil {
			return Configuration{}, fmt.Errorf("config: read %s: %w", o.file, err)
		}
	}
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
	if err := v.Unmarshal(&cfg); err != nil {
		return Configuration{}, fmt.Errorf("config: decode: %w", err)
	}
	home, err := expandHome(cfg.Home)
	if err != nil {
		return Configuration{}, err
	}
	cfg.Home = home
	if err := cfg.validate(); err != nil {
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
