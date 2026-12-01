// Package service holds the contracts of the service layer the use cases call.
package service

import (
	"context"
	"os"

	"github.com/cucumber/godog"
)

// Runs a plan: the ungrouped scenarios in parallel, each group's one at a time in the order
// written, never more than the run's limit at once. What ran is told on the plan's Events.
type Runner interface {
	Run(ctx context.Context, plan RunPlan) error
}

// Lists the started plugins, in alias order: nothing before they start or after they stop.
type PluginService interface {
	List() []Plugin
}

// File is the configuration's plugin file as written; Settings are nil when the graph does not resolve them.
type Plugin struct {
	Alias       string
	Name        string
	Description string
	Version     string
	Kind        string
	File        string
	Settings    []PluginSetting
}

// One schema leaf that has a value, by its dotted Key. Value is a string, a float64, a
// bool or a []any of strings, and always nil when Sensitive.
type PluginSetting struct {
	Key       string
	Value     any
	Sensitive bool
}

// Parse returns the feature together with a group error, so a caller can still check its steps; any other error comes alone.
type FeatureParser interface {
	Parse(ctx context.Context, src FeatureSource) (FeatureFile, error)
}

// With root set, path lies inside the root's directory and every read, the sources' included, goes through root,
// so a symlink at any depth that leaves it is never followed.
type DiscoveryService interface {
	Discover(ctx context.Context, root *os.Root, path string) ([]FeatureSource, error)
}

// uri is a scenario's Uri. Whoever runs the suite makes the folder on first use, from any of the suite's goroutines,
// and removes it; each scenario's folder is made inside it.
type FeatureWorkDirFunc func(uri string) (string, error)

// Called while or after a step changed the scenario's engine activity, with all that is known so far, from a goroutine
// other than the step's while it runs. p is the scenario godog handed the Before hooks.
type ActivityReporter func(p *godog.Scenario, activity EngineActivity)

// Its hooks find the scenario's ScenarioIdentity on their ctx.
type ScenarioInitializer func(dir FeatureWorkDirFunc, report ActivityReporter, sc *godog.ScenarioContext)

// The execution, the collection, the feature and the scenario a scenario runs as; Collection is "" for a feature file
// run on its own.
type ScenarioIdentity struct {
	ExecutionID, ExecutionName string
	Collection, Feature        string
	Scenario                   string
}

type scenarioIdentityKey struct{}

func WithScenarioIdentity(ctx context.Context, id ScenarioIdentity) context.Context {
	return context.WithValue(ctx, scenarioIdentityKey{}, id)
}

// The zero value when ctx carries none.
func ScenarioIdentityOf(ctx context.Context) ScenarioIdentity {
	id, _ := ctx.Value(scenarioIdentityKey{}).(ScenarioIdentity)
	return id
}
