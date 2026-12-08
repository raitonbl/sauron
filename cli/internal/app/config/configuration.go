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
	Parameters map[string]string `mapstructure:"-"`
	// By preset name, the values of the scenarios tagged with it; Parameters are the others'.
	PresetParameters map[string]map[string]string `mapstructure:"-"`
	// The execution's date, pinned once, before its presets are filled; zero reads the clock.
	Date time.Time `mapstructure:"-"`
	// Every <EnvPrefix>_PLUGIN_* variable; only the plugin host, which knows the schemas, resolves them.
	PluginEnvironment map[string]string `mapstructure:"-"`
	HostFiles         HostFiles         `mapstructure:"-"`
	// The one Load was given, so a message can name a variable it reads.
	EnvPrefix string `mapstructure:"-"`
	// The most scenarios one run executes at once: a run's, never the file's.
	Concurrency int `mapstructure:"-"`
	// <EnvPrefix>_HOME, absolute; never a key. Read by Load.
	Home       string            `mapstructure:"-"`
	Execution  Execution         `mapstructure:"execution"`
	Plugins    map[string]Plugin `mapstructure:"plugins"`
	Types      map[string]Type   `mapstructure:"types"`
	Log        Log               `mapstructure:"log"`
	HTTP       HTTP              `mapstructure:"http"`
	Archive    Archive           `mapstructure:"archive"`
	Registries Registries        `mapstructure:"registries"`
	Web        Web               `mapstructure:"web"`
}

type Execution struct {
	ScenarioTimeout      time.Duration `mapstructure:"scenario_timeout"`
	PostExecutionCleanup Cleanup       `mapstructure:"post_execution_cleanup"`
	Commands             Commands      `mapstructure:"commands"`
	Logs                 JobLogs       `mapstructure:"logs"`
	Poll                 Poll          `mapstructure:"poll"`
}

type JobLogs struct {
	MaxSize Size `mapstructure:"max_size"`
}

// How a step waits: the first probe is immediate, the next follows after Initial,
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

// A name of the application's own (<envPrefix>_*) is refused: it may hold a secret.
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

// The ceiling on the scenarios that run at once, every run counted.
func MachineConcurrencyLimit() int {
	return runtime.GOMAXPROCS(0)
}

// The os.MkdirTemp pattern of a report folder the application chooses, named as the home folder is (sauron-report-*).
func (c Configuration) ReportDirectoryPattern() string {
	return strings.ToLower(c.EnvPrefix) + "-report-*"
}

func (c Configuration) Public() map[string]any {
	return c.prune(c.PublicWithEmpty())
}

// Holds no token and no plugin settings, which may hold some. Every key stays, so a dynamic value
// may name one that is not set.
func (c Configuration) PublicWithEmpty() map[string]any {
	engines := make(map[string]any, len(c.Engines))
	for name, e := range c.Engines {
		engines[name] = map[string]any{"kind": e.Kind, "url": e.URL, "namespace": e.Namespace, "refParameter": e.GitRefParameter, "$ref": e.Ref}
	}
	return map[string]any{
		"repository": map[string]any{"kind": c.Repository.Kind, "url": c.Repository.URL},
		"engines":    engines,
		"execution": map[string]any{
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

// Drops in place, recursively, every key whose value is an empty string, list or map.
func (c Configuration) prune(m map[string]any) map[string]any {
	for k, v := range m {
		switch v := v.(type) {
		case map[string]any:
			if len(c.prune(v)) == 0 {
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

// Leaves to the command that runs scenarios whether a repository or an engine is needed at all.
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
		c.Registries.validate(c.HTTP.Servers), c.Execution.validate(), c.Execution.Commands.validate(envPrefix), c.Archive.validate(), c.Web.validate())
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
	if len(c.Engines) == 1 {
		for n := range c.Engines {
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
