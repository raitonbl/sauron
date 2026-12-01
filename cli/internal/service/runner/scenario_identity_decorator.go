package runner

import (
	"context"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// Puts the scenario's service.ScenarioIdentity on the ctx of the hooks registered inside it.
type scenarioIdentityDecorator struct {
	executionID, executionName string
	// By path, which is each pickle's Uri.
	features map[string]service.FeatureFile
}

func newScenarioIdentityDecorator(executionID, executionName string, features []service.FeatureFile) *scenarioIdentityDecorator {
	d := &scenarioIdentityDecorator{executionID: executionID, executionName: executionName, features: map[string]service.FeatureFile{}}
	for _, f := range features {
		d.features[f.Source.Path] = f
	}
	return d
}

func (d *scenarioIdentityDecorator) decorate(next scenarioHookRegistrar) scenarioHookRegistrar {
	return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			f := d.features[p.Uri]
			return service.WithScenarioIdentity(ctx, service.ScenarioIdentity{
				ExecutionID: d.executionID, ExecutionName: d.executionName,
				Collection: f.Source.Collection, Feature: f.Name, Scenario: p.Name,
			}), nil
		})
		next(s, dir, report, sc)
	}
}
