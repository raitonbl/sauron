// Package service holds the contracts of the service layer the use cases call; service/discovery
// and service/execution implement them.
package service

import (
	"context"
	"errors"

	"github.com/cucumber/godog"
)

var ErrNotImplemented = errors.New("executor: step not implemented")

// ExecutionService runs a plan: the ungrouped scenarios in parallel, each group's one at a
// time in the order written, and never more than the run's limit at once; results keep
// the order written. A run that fails after scenarios ran returns what ran with its error.
type ExecutionService interface {
	Run(ctx context.Context, plan ExecutionPlan) (*ExecutionResult, error)
}

// FeatureParser reads a feature file. Parse returns the feature together with a group
// error, so a caller can still check its steps; any other error comes with no feature.
type FeatureParser interface {
	Parse(ctx context.Context, src Source) (Feature, error)
}

type DiscoveryService interface {
	Discover(ctx context.Context, path string) ([]Source, error)
}

// FeatureDir gives the folder of the feature file at uri, a scenario's Uri. Whoever runs
// the suite makes it on first use, from any of the suite's goroutines, and removes it;
// each scenario's folder is made inside it.
type FeatureDir func(uri string) (string, error)

// ActivityReporter is told a scenario's engine activity while or after a step changed it, all
// that is known so far each time, from a goroutine other than the step's while it runs. p is the
// scenario godog handed the Before hooks. It returns nothing, so a report never fails the
// scenario.
type ActivityReporter func(p *godog.Scenario, activity EngineActivity)

// ScenarioInitializer binds a scenario's steps and reports its activity to report; the integration
// root implements it.
type ScenarioInitializer func(dir FeatureDir, report ActivityReporter, sc *godog.ScenarioContext)
