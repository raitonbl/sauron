package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

// Decodes the Configuration from, by increasing precedence: the defaults, the optional file (--config, else
// <home>/configuration.yaml or <home>/configuration.json), <envPrefix>_* variables
// (execution.scenario_timeout => SAURON_EXECUTION_SCENARIO_TIMEOUT) and key=value overrides.
// It checks the structure only: what a command needs beyond it is Require's.
func Load(envPrefix string, opts ...Option) (Configuration, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	home, err := homeOf(envPrefix, o.home)
	if err != nil {
		return Configuration{}, err
	}
	v := viper.New()
	v.SetEnvPrefix(envPrefix)
	v.SetEnvKeyReplacer(envKeyReplacer)
	v.AutomaticEnv()
	for key, value := range defaults {
		v.SetDefault(key, value)
	}
	file, err := configurationFile(o.file, home)
	if err != nil {
		return Configuration{}, err
	}
	if file != "" {
		if err := mergeFile(v, file); err != nil {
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
	if v.IsSet("parameters") {
		return Configuration{}, fmt.Errorf("%w: parameters belong to a run: give them to sauron run with --set <name>=<value>, or %s_PARAMETER_<NAME>", ErrInvalid, envPrefix)
	}
	var cfg Configuration
	var decoded mapstructure.Metadata
	if err := v.Unmarshal(&cfg, viper.DecodeHook(textHooks), func(c *mapstructure.DecoderConfig) { c.Metadata = &decoded }); err != nil {
		return Configuration{}, fmt.Errorf("config: decode: %w", err)
	}
	// Engines and custom types keep their unknown keys for their own errors, and a plugin's settings
	// are checked by the plugin host against the plugin's schema, so none of them is here.
	if len(decoded.Unused) > 0 {
		return Configuration{}, fmt.Errorf("%w: unknown keys %s", ErrInvalid, strings.Join(slices.Sorted(slices.Values(decoded.Unused)), ", "))
	}
	return complete(cfg, home, envPrefix, o)
}

var envKeyReplacer = strings.NewReplacer(".", "_", "-", "_")

func complete(cfg Configuration, home, envPrefix string, o options) (Configuration, error) {
	cfg.Home = home
	cfg.EnvPrefix = envPrefix
	if err := cfg.validate(envPrefix); err != nil {
		return Configuration{}, err
	}
	name, err := cfg.selectEngine(o.engine)
	if err != nil {
		return Configuration{}, err
	}
	cfg.EngineName = name
	if cfg.Concurrency, err = concurrency(o.concurrency); err != nil {
		return Configuration{}, err
	}
	if cfg.HostFiles, err = resolveHostFiles(os.Getenv, os.UserHomeDir, runtime.GOOS); err != nil {
		return Configuration{}, err
	}
	if cfg.Parameters, err = parameters(envPrefix, os.Environ(), o.parameters); err != nil {
		return Configuration{}, err
	}
	cfg.PluginEnvironment = pluginEnvironment(envPrefix, os.Environ())
	return cfg, nil
}

func concurrency(given *int) (int, error) {
	if given == nil {
		return 1, nil
	}
	switch n := *given; {
	case n < 1:
		return 0, fmt.Errorf("%w: concurrency %d: at least 1", ErrInvalid, n)
	case n > MachineConcurrencyLimit():
		return 0, fmt.Errorf("%w: concurrency %d: at most %d on this machine", ErrInvalid, n, MachineConcurrencyLimit())
	default:
		return n, nil
	}
}

func defaultServerKeys(v *viper.Viper) {
	for name := range v.GetStringMap("http.servers") {
		for _, key := range serverKeys {
			v.SetDefault("http.servers."+name+"."+key, "")
		}
	}
}

const (
	apiVersion        = "sauron.raitonbl.github.io/v1"
	configurationKind = "Configuration"
)

// Everything but the header is under spec; the environment and the overrides address the same keys without that level.
func mergeFile(v *viper.Viper, path string) error {
	spec, err := readSpec(path)
	if err != nil {
		return err
	}
	if err := v.MergeConfigMap(spec); err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}
	return nil
}

// The file --config names, else the first of configuration.yaml, configuration.json in home; "" when none exists.
// Only a missing file is absent: a directory there passes and fails in readSpec.
func configurationFile(given, home string) (string, error) {
	if given != "" {
		return given, nil
	}
	for _, name := range []string{"configuration.yaml", "configuration.json"} {
		path := filepath.Join(home, name)
		_, err := os.Stat(path)
		if err == nil {
			return path, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("config: read %s: %w", path, err)
		}
	}
	return "", nil
}

func readSpec(path string) (map[string]any, error) {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	// viper folds every key to lower case; Get keeps a value as the file writes it.
	doc := map[string]any{"apiVersion": v.Get("apiVersion"), "kind": v.Get("kind"), "spec": v.Get("spec")}
	for key := range v.AllSettings() {
		if key != "apiversion" && key != "kind" && key != "spec" {
			doc[key] = v.Get(key)
		}
	}
	spec, err := documentSpec(doc, configurationKind)
	if err == nil && spec != nil {
		err = checkSpec(spec)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalid, path, err)
	}
	return spec, nil
}

// The spec of a document of kind, nil when it has none: a document holds apiVersion, kind and spec, and nothing else.
func documentSpec(doc map[string]any, kind string) (map[string]any, error) {
	if got := textOf(doc["apiVersion"]); got != apiVersion {
		return nil, fmt.Errorf("apiVersion %q is not %s", got, apiVersion)
	}
	if got := textOf(doc["kind"]); got != kind {
		return nil, fmt.Errorf("kind %q is not %s", got, kind)
	}
	for _, key := range slices.Sorted(maps.Keys(doc)) {
		if key != "apiVersion" && key != "kind" && key != "spec" {
			return nil, fmt.Errorf("%s is not apiVersion, kind or spec: every setting goes under spec", key)
		}
	}
	switch spec := doc["spec"].(type) {
	case nil:
		return nil, nil
	case map[string]any:
		return spec, nil
	default:
		return nil, errors.New("spec is not a mapping")
	}
}

func textOf(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// Letters, digits and underscores, not starting with a digit.
func ValidParameterName(name string) bool {
	return identifier.MatchString(name)
}

// environ's <envPrefix>_PARAMETER_<NAME> variables, named in lower case, then given, which win.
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
		if !ok || !ValidParameterName(name) {
			return nil, fmt.Errorf("%w: parameter %q is not name=value, with a name of letters, digits and underscores", ErrInvalid, p)
		}
		out[name] = value
	}
	return out, nil
}

// The <envPrefix>_PLUGIN_<NAME>_<PATH> variables of environ, by name. Neither
// viper's <envPrefix>_PLUGINS_* nor go-plugin's cookie <envPrefix>_PLUGIN carries that prefix.
func pluginEnvironment(envPrefix string, environ []string) map[string]string {
	out := map[string]string{}
	prefix := envPrefix + "_PLUGIN_"
	for _, kv := range environ {
		key, value, _ := strings.Cut(kv, "=")
		if name, ok := strings.CutPrefix(key, prefix); ok && name != "" {
			out[key] = value
		}
	}
	return out
}

// given (--home), else <envPrefix>_HOME, else ~/.<prefix>; ~ is expanded. A relative --home is read from the current
// folder once, here; a relative variable is refused, as the root of every project and execution must not move with
// the folder the command starts from.
func homeOf(envPrefix, flag string) (string, error) {
	if flag != "" {
		home, err := expandHome(flag)
		if err != nil {
			return "", err
		}
		abs, err := filepath.Abs(home)
		if err != nil {
			return "", fmt.Errorf("config: --home %q: %w", flag, err)
		}
		return abs, nil
	}
	variable := envPrefix + "_HOME"
	given := os.Getenv(variable)
	if given == "" {
		given = homeDefault(envPrefix)
	}
	home, err := expandHome(given)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("%w: %s %q: not an absolute path or one under ~/", ErrInvalid, variable, given)
	}
	return home, nil
}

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
