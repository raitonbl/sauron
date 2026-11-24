package integration

import "github.com/cucumber/godog"

type Feature struct {
	Path string
	// Dir is the folder of the batch the scenario runs in, named after its feature file,
	// made and removed by whoever runs the batch; each scenario's folder is made inside it.
	Dir string
}

type Initializer func(f Feature, sc *godog.ScenarioContext)
