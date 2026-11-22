package integration

import "github.com/cucumber/godog"

// Feature is the feature file a scenario belongs to.
type Feature struct {
	// Path is the feature file's path.
	Path string
	// Dir is the feature's folder, made and removed by whoever runs the feature; each
	// scenario's folder is made inside it.
	Dir string
}

// Initializer binds the steps of a scenario of f to the providers. The executor adapts it
// to godog's ScenarioInitializer, once per feature file.
type Initializer func(f Feature, sc *godog.ScenarioContext)
