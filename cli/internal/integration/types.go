package integration

import "github.com/cucumber/godog"

// FeatureDir gives the folder of the feature file at uri, a scenario's Uri. Whoever runs
// the suite makes it on first use, from any of the suite's goroutines, and removes it;
// each scenario's folder is made inside it.
type FeatureDir func(uri string) (string, error)

type Initializer func(dir FeatureDir, sc *godog.ScenarioContext)
