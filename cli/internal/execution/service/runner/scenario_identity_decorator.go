package runner

import (
	"context"

	"github.com/cucumber/godog"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Puts the scenario's service.ScenarioIdentity on the ctx of the hooks registered inside it.
type scenarioIdentityDecorator struct {
	executionID, executionName string
	// By path, which is each pickle's Uri.
	features map[string]model.FeatureFile
}

func newScenarioIdentityDecorator(executionID, executionName string, features []model.FeatureFile) *scenarioIdentityDecorator {
	d := &scenarioIdentityDecorator{executionID: executionID, executionName: executionName, features: map[string]model.FeatureFile{}}
	for _, f := range features {
		d.features[f.Source.Path] = f
	}
	return d
}

func (d *scenarioIdentityDecorator) decorate(next scenarioHookRegistrar) scenarioHookRegistrar {
	return func(s *scenarioHookState, dir service.FeatureWorkDirFunc, report service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			f := d.features[p.Uri]
			return model.WithScenarioIdentity(ctx, model.ScenarioIdentity{
				ExecutionID: d.executionID, ExecutionName: d.executionName,
				Project: f.Source.Project, Feature: f.Name, Scenario: p.Name,
			}), nil
		})
		next(s, dir, report, sc)
	}
}
