package config

import (
	"fmt"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/viper"
)

// load decodes the Configuration from, by increasing precedence: the defaults, the
// optional configuration file read from fs, <envPrefix>_* environment variables
// (execution.job_timeout ⇒ HECATE_EXECUTION_JOB_TIMEOUT) and key=value overrides.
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
	if err := cfg.validate(); err != nil {
		return Configuration{}, err
	}
	return cfg, nil
}
