package config

import "time"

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
	// Home is Hecate's own directory, from <APPNAME>_HOME, ~/.<appname> by default; its
	// plugin/ subdirectory is where relative plugin files are.
	Home    string            `mapstructure:"home"`
	Plugins map[string]Plugin `mapstructure:"plugins"`
	Log     Log               `mapstructure:"log"`
}

// Execution is how every scenario is executed: how long it may run and what it leaves
// behind.
type Execution struct {
	// ScenarioTimeout bounds each scenario: every step waits until that deadline at
	// most. How long a workflow or a job may take is the scenario's to say (`should take
	// at most`).
	ScenarioTimeout      time.Duration `mapstructure:"scenario_timeout"`
	PostExecutionCleanup Cleanup       `mapstructure:"post_execution_cleanup"`
	// Concurrency is how many scenarios of one book or feature file run at once.
	Concurrency int `mapstructure:"concurrency"`
}

// Cleanup controls whether Hecate, once a scenario has run, closes the merge requests
// it opened on existing branches. Branches created for a test are always removed.
type Cleanup struct {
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
