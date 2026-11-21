package config

import (
	"fmt"
	"os"
	"path/filepath"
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
	return cfg, nil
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
