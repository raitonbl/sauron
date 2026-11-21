package integration

import (
	"errors"
	"fmt"
	"sync"

	"github.com/cucumber/godog"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
	"go.uber.org/zap"
)

func bindToEngine(sc *godog.ScenarioContext, e workflow.Engine) {
	//TODO implement me
}

func bindToRepository(sc *godog.ScenarioContext, e workflow.Repository) {
	//TODO implement me
}

func newPluginRegistry(
	l *zap.Logger,
	pluginRegistry plugin.Registry,
	engineFactory workflow.EngineFactory,
	repositoryFactory workflow.RepositoryFactory,
) Initializer {
	return func(sc *godog.ScenarioContext) {
		state := &stateImplementation{
			ref: nil, values: &sync.Map{},
		}

		var problems []error
		if repository, err := repositoryFactory.New(state); err != nil {
			problems = append(problems, fmt.Errorf(
				"Unable to bind scenario to repository expressions. caused by: %w", err,
			))
		} else {
			bindToRepository(sc, repository)
		}

		if engine, err := engineFactory.New(state); err != nil {
			problems = append(problems, fmt.Errorf(
				"Unable to bind scenario to engine expressions. caused by: %w", err,
			))
		} else {
			bindToEngine(sc, engine)
		}

		if err := pluginRegistry.BindTo(sc); err != nil {
			problems = append(problems, fmt.Errorf(
				"Unable to bind scenario to plugin expressions. caused by: %w", err,
			))
		}

		if len(problems) > 0 {
			l.Error(
				"Couldn't configure the Scenario properly due to an error", zap.Error(errors.Join(problems...)),
			)
		}

	}
}
