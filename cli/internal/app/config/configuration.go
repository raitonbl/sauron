package config

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Configuration is the CLI configuration: everything about where and how a scenario
// runs. A test never carries addresses, credentials, timeouts or cleanup.
type Configuration struct {
	Repository Repository        `mapstructure:"repository"`
	Engines    map[string]Engine `mapstructure:"engines"`
	EngineName string            `mapstructure:"-"`
	// Parameters are the test parameters given on the command line, as text. They
	// belong to one run, never to the configuration file.
	Parameters map[string]string `mapstructure:"-"`
	Execution  Execution         `mapstructure:"execution"`
	// Home is Sauron's own directory, from <APPNAME>_HOME, ~/.<appname> by default; its
	// plugin/ subdirectory is where relative plugin files are.
	Home    string            `mapstructure:"home"`
	Plugins map[string]Plugin `mapstructure:"plugins"`
	// Types are the custom placeholder types, by name, which plugins' sentences use.
	Types map[string]Type `mapstructure:"types"`
	Log   Log             `mapstructure:"log"`
	// HTTP and Archive hold credentials and limits; neither is public.
	HTTP       HTTP       `mapstructure:"http"`
	Archive    Archive    `mapstructure:"archive"`
	Registries Registries `mapstructure:"registries"`
}

// Execution is how every scenario is executed: how long it may run and what it leaves
// behind.
type Execution struct {
	// ScenarioTimeout bounds each scenario: every step waits until that deadline at
	// most. How long a workflow or a job may take is the scenario's to say (`should take
	// at most`).
	ScenarioTimeout      time.Duration `mapstructure:"scenario_timeout"`
	PostExecutionCleanup Cleanup       `mapstructure:"post_execution_cleanup"`
	// Concurrency is how many feature files run at once on the application's pool, one per
	// CPU at 0 or below; the scenarios of one feature file always run one after another.
	Concurrency int      `mapstructure:"concurrency"`
	Commands    Commands `mapstructure:"commands"`
}

// Commands bounds the programs and containers a scenario runs.
type Commands struct {
	// Environment names the host's variables passed to a local run, beside PATH, HOME,
	// TMPDIR, LANG and LC_ALL.
	Environment []string `mapstructure:"environment"`
	// MaxOutput caps each of a run's output streams; a run that writes more fails.
	MaxOutput Size `mapstructure:"max_output"`
}

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// validate refuses a name of the application's own (<envPrefix>_*), which may hold a
// secret.
func (c Commands) validate(envPrefix string) error {
	errs := make([]error, 0, len(c.Environment))
	for _, name := range c.Environment {
		switch {
		case !variableName.MatchString(name):
			errs = append(errs, fmt.Errorf("execution.commands.environment %q: not a variable name", name))
		case strings.HasPrefix(strings.ToUpper(name), envPrefix+"_"):
			errs = append(errs, fmt.Errorf("execution.commands.environment %q: a %s_ variable is never passed to a command", name, envPrefix))
		}
	}
	return errors.Join(errs...)
}

// Cleanup controls whether Sauron, once a scenario has run, closes the merge requests
// it opened. It is the only part of the cleanup that is optional: the branches a test
// created are always deleted and the runs still going are always cancelled or stopped.
// A commit on an existing branch is never undone.
type Cleanup struct {
	// Enabled closes the merge requests the scenario opened.
	Enabled bool `mapstructure:"enabled"`
}

// Log configures the ECS logger, which writes to stderr.
type Log struct {
	// Level is debug, info, warn or error; debug also shows fx's own events.
	Level string `mapstructure:"level"`
}

// Engine returns the engine the scenarios run on, EngineName, if any.
func (c Configuration) Engine() (Engine, bool) {
	e, ok := c.Engines[c.EngineName]
	return e, ok
}

// Public is the configuration a dynamic value may read: the repository and the
// engines by address and kind, how scenarios execute, and the registries. No token, and
// no plugin settings, which may hold some.
func (c Configuration) Public() map[string]any {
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
