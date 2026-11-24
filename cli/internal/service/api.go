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

// ScenarioInitializer binds a scenario's steps; the integration root implements it.
type ScenarioInitializer func(dir FeatureDir, sc *godog.ScenarioContext)

// Monitor is told of a run's events. The execution service delivers one event at a time,
// each scenario's in order, and waits for Notify to return.
type Monitor interface {
	Notify(e Event)
}

type MonitorFunc func(e Event)

func (f MonitorFunc) Notify(e Event) {
	f(e)
}
