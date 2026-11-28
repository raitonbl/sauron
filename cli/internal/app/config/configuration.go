package config

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

var ErrInvalid = errors.New("config: invalid")

type Configuration struct {
	Repository Repository        `mapstructure:"repository"`
	Engines    map[string]Engine `mapstructure:"engines"`
	EngineName string            `mapstructure:"-"`
	// Parameters belong to one run, never to the configuration file.
	Parameters map[string]string `mapstructure:"-"`
	// PluginEnvironment holds every <EnvPrefix>_PLUGIN_* variable set, by name; only the
	// plugin host, which knows the plugins' schemas, resolves them.
	PluginEnvironment map[string]string `mapstructure:"-"`
	Host              Host              `mapstructure:"-"`
	// EnvPrefix is the one Load was given, so a message can name a variable it reads.
	EnvPrefix  string            `mapstructure:"-"`
	Execution  Execution         `mapstructure:"execution"`
	Home       string            `mapstructure:"home"`
	Plugins    map[string]Plugin `mapstructure:"plugins"`
	Types      map[string]Type   `mapstructure:"types"`
	Log        Log               `mapstructure:"log"`
	HTTP       HTTP              `mapstructure:"http"`
	Archive    Archive           `mapstructure:"archive"`
	Registries Registries        `mapstructure:"registries"`
}

type Execution struct {
	ScenarioTimeout      time.Duration `mapstructure:"scenario_timeout"`
	PostExecutionCleanup Cleanup       `mapstructure:"post_execution_cleanup"`
	Concurrency          int           `mapstructure:"concurrency"`
	Commands             Commands      `mapstructure:"commands"`
	Logs                 Logs          `mapstructure:"logs"`
	Poll                 Poll          `mapstructure:"poll"`
}

type Logs struct {
	MaxSize Size `mapstructure:"max_size"`
}

// Poll is how a step waits: the first probe is immediate, the next follows after Initial,
// and the interval doubles up to Max.
type Poll struct {
	Initial time.Duration `mapstructure:"initial"`
	Max     time.Duration `mapstructure:"max"`
}

func (e Execution) validate() error {
	var errs []error
	if e.Logs.MaxSize <= 0 {
		errs = append(errs, fmt.Errorf("execution.logs.max_size %d: must be positive", e.Logs.MaxSize))
	}
	switch {
	case e.Poll.Initial <= 0:
		errs = append(errs, fmt.Errorf("execution.poll.initial %s: must be positive", e.Poll.Initial))
	case e.Poll.Initial > e.Poll.Max:
		errs = append(errs, fmt.Errorf("execution.poll.initial %s: more than execution.poll.max %s", e.Poll.Initial, e.Poll.Max))
	}
	return errors.Join(errs...)
}

type Commands struct {
	Environment []string `mapstructure:"environment"`
	MaxOutput   Size     `mapstructure:"max_output"`
}

var (
	identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// validate refuses a name of the application's own (<envPrefix>_*), which may hold a
// secret.
func (c Commands) validate(envPrefix string) error {
	errs := make([]error, 0, len(c.Environment))
	for _, name := range c.Environment {
		switch {
		case !identifier.MatchString(name):
			errs = append(errs, fmt.Errorf("execution.commands.environment %q: not a variable name", name))
		case strings.HasPrefix(strings.ToUpper(name), envPrefix+"_"):
			errs = append(errs, fmt.Errorf("execution.commands.environment %q: a %s_ variable is never passed to a command", name, envPrefix))
		}
	}
	return errors.Join(errs...)
}

// Only closing the merge requests is optional: the branches a test created are always deleted and
// the runs still going are always cancelled or stopped. A commit on an existing branch is never undone.
type Cleanup struct {
	Enabled bool `mapstructure:"enabled"`
}

type Log struct {
	Level string `mapstructure:"level"`
}

func (c Configuration) Engine() (Engine, bool) {
	e, ok := c.Engines[c.EngineName]
	return e, ok
}

// Concurrency is the most scenarios a run executes at once: the execution limit (GOMAXPROCS when not positive),
// capped by the selected engine's.
func (c Configuration) Concurrency() int {
	n := c.Execution.Concurrency
	if n <= 0 {
		n = runtime.GOMAXPROCS(0)
	}
	if engine, ok := c.Engine(); ok && engine.Concurrency != nil {
		n = min(n, *engine.Concurrency)
	}
	return n
}

// Public is PublicWithEmpty without its empty values.
func (c Configuration) Public() map[string]any {
	return prune(c.PublicWithEmpty())
}

// PublicWithEmpty holds no token and no plugin settings, which may hold some. It keeps every key, so a dynamic value
// may name one that is not set.
func (c Configuration) PublicWithEmpty() map[string]any {
	engines := make(map[string]any, len(c.Engines))
	for name, e := range c.Engines {
		engines[name] = map[string]any{"kind": e.Kind, "url": e.URL, "namespace": e.Namespace, "refParameter": e.RefParameter, "$ref": e.Ref}
	}
	return map[string]any{
		"repository": map[string]any{"kind": c.Repository.Kind, "url": c.Repository.URL},
		"engines":    engines,
		"execution": map[string]any{
			"concurrency":            c.Execution.Concurrency,
			"scenario_timeout":       c.Execution.ScenarioTimeout.String(),
			"post_execution_cleanup": map[string]any{"enabled": c.Execution.PostExecutionCleanup.Enabled},
			"commands": map[string]any{
				"environment": append([]string{}, c.Execution.Commands.Environment...),
				"max_output":  int64(c.Execution.Commands.MaxOutput),
			},
		},
		"registries": c.Registries.public(),
	}
}

// prune drops, recursively, the keys whose value is an empty string, list or map, a map it empties included.
func prune(m map[string]any) map[string]any {
	for k, v := range m {
		switch v := v.(type) {
		case map[string]any:
			if len(prune(v)) == 0 {
				delete(m, k)
			}
		case string:
			if v == "" {
				delete(m, k)
			}
		case []string:
			if len(v) == 0 {
				delete(m, k)
			}
		}
	}
	return m
}

// validate leaves to the command that runs scenarios whether a repository or an engine is needed at all.
func (c Configuration) validate(envPrefix string) error {
	errs := []error{c.Repository.validate()}
	var defaults []string
	for _, name := range slices.Sorted(maps.Keys(c.Engines)) {
		e := c.Engines[name]
		if err := e.validate(c.Repository); err != nil {
			errs = append(errs, fmt.Errorf("engine %q: %w", name, err))
		}
		if e.Default {
			defaults = append(defaults, name)
		}
	}
	if len(defaults) > 1 {
		errs = append(errs, fmt.Errorf("engines %s are all default: mark at most one default: true", strings.Join(defaults, ", ")))
	}
	errs = append(errs, c.validatePlugins(), c.validateTypes(), c.HTTP.validate(c.Repository),
		c.Registries.validate(c.HTTP.Servers), c.Execution.validate(), c.Execution.Commands.validate(envPrefix), c.Archive.validate())
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

func (c Configuration) selectEngine(name string) (string, error) {
	if name != "" {
		if _, ok := c.Engines[name]; !ok {
			return "", fmt.Errorf("%w: engine %q is not configured; the engines are: %s", ErrInvalid, name, strings.Join(slices.Sorted(maps.Keys(c.Engines)), ", "))
		}
		return name, nil
	}
	for _, n := range slices.Sorted(maps.Keys(c.Engines)) {
		if c.Engines[n].Default {
			return n, nil
		}
	}
	return "", nil
}

type Archive struct {
	MaxExtractedSize  Size `mapstructure:"max_extracted_size"`
	MaxEntries        int  `mapstructure:"max_entries"`
	MaxSavedEntrySize Size `mapstructure:"max_saved_entry_size"`
}

func (a Archive) validate() error {
	if a.MaxSavedEntrySize <= 0 {
		return fmt.Errorf("archive.max_saved_entry_size %d: must be positive", a.MaxSavedEntrySize)
	}
	return nil
}
