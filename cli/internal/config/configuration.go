package config

import "time"

// Configuration is the CLI configuration: everything about where and how a scenario
// runs. A test never carries addresses, credentials, timeouts or cleanup.
type Configuration struct {
	// Services are the CI instances a scenario names, by name.
	Services  map[string]Service `mapstructure:"services"`
	Execution Execution          `mapstructure:"execution"`
	Plugins   Plugins            `mapstructure:"plugins"`
	Log       Log                `mapstructure:"log"`
}

// Service is one CI instance. Type names a built-in workflow adapter (gitlab, github,
// argo) or an external plugin; Settings holds every other key, read by that adapter.
type Service struct {
	Type     string         `mapstructure:"type"`
	URL      string         `mapstructure:"url"`
	Settings map[string]any `mapstructure:",remain"`
}

// Execution is how every scenario is executed: how long its expectations are checked
// and what it leaves behind.
//
// The timeouts bound how long an expectation on a job or a workflow is checked; a
// `within` prefix in a scenario overrides them for one sentence.
type Execution struct {
	JobTimeout           time.Duration `mapstructure:"job_timeout"`
	WorkflowTimeout      time.Duration `mapstructure:"workflow_timeout"`
	PostExecutionCleanup Cleanup       `mapstructure:"post_execution_cleanup"`
	// Concurrency is how many scenarios of one book or feature file run at once.
	Concurrency int `mapstructure:"concurrency"`
}

// Cleanup controls whether Hecate, once a scenario has run, closes the merge requests
// it opened on existing branches. Branches created for a test are always removed.
type Cleanup struct {
	Enabled bool `mapstructure:"enabled"`
}

// Plugins locates the external plugin binaries.
type Plugins struct {
	Dir string `mapstructure:"dir"`
}

// Log configures the ECS logger, which writes to stderr.
type Log struct {
	// Level is debug, info, warn or error; debug also shows fx's own events.
	Level string `mapstructure:"level"`
}
