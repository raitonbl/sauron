package integration

import "github.com/cucumber/godog"

// Initializer binds a scenario's steps to the providers: the godog
// ScenarioInitializer of every execution.
type Initializer func(*godog.ScenarioContext)
