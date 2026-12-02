// Package service holds the contracts of the service layer the use cases call.
package service

import (
	"context"
	"errors"

	"github.com/raitonbl/sauron/cli/internal/execution/model"

	"github.com/cucumber/godog"
)

// Runs a plan: the ungrouped scenarios in parallel, each group's one at a time in the order
// written, never more than the run's limit at once. What ran is told on the plan's Events.
type Runner interface {
	Run(ctx context.Context, plan RunPlan) error
}

// Lists the started plugins, in alias order: nothing before they start or after they stop.
type PluginService interface {
	List() []model.Plugin
}

var ErrGroupTag = errors.New("group")

const GroupTagPrefix = "@sauron_group_"

// Parse returns the feature together with a group error, so a caller can still check its steps; any other error comes alone.
type FeatureParser interface {
	Parse(ctx context.Context, src model.FeatureSource) (model.FeatureFile, error)
}

type DiscoveryService interface {
	// The *.feature files directly in src.Root, sorted, each with Project = src.Name, Root = src.Root and Path =
	// src.Path joined with the file's name. Every read goes through src.Root, so a symbolic link out is never followed.
	Discover(ctx context.Context, src *ProjectSource) ([]model.FeatureSource, error)
}

// uri is a scenario's Uri. Whoever runs the suite makes the folder on first use, from any of the suite's goroutines,
// and removes it; each scenario's folder is made inside it.
type FeatureWorkDirFunc func(uri string) (string, error)

// Called while or after a step changed the scenario's engine activity, with all that is known so far, from a goroutine
// other than the step's while it runs. p is the scenario godog handed the Before hooks.
type ActivityReporter func(p *godog.Scenario, activity model.EngineActivity)

// Its hooks find the scenario's ScenarioIdentity on their ctx.
type ScenarioInitializer func(dir FeatureWorkDirFunc, report ActivityReporter, sc *godog.ScenarioContext)

type APIEventEncoder func(model.ExecutionChange) model.APIEvent
