package usecase

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
)

func catalogFxOptions() fx.Option {
	return fx.Options(integration.NewFxOptions(), plugin.NewFxOptions())
}

// NewRunnerFxOptions is what one execution's graph runs on: tracing, the catalog, the plugins launched and
// configured, so a plugin that does not start or refuses its settings fails the run before any scenario.
func NewRunnerFxOptions() fx.Option {
	return fx.Options(
		telemetry.WithTracing(),
		catalogFxOptions(),
		plugin.WithConfigure(),
	)
}

// NewRunFxOptions is what run's use case runs on. The graph must also hold a service.ExecutionService, which
// the command adds as the scheduler and a service.RunnerFactory.
func NewRunFxOptions() fx.Option {
	return fx.Options(
		NewRunnerFxOptions(),
		fx.Provide(NewRunUseCase),
	)
}

// NewValidateFxOptions takes the catalog once the plugins have launched with the application, so a
// plugin's sentence the configuration cannot resolve, such as one with an undefined custom type, fails validate,
// and so do settings a plugin's schema refuses. It configures none, so a required sensitive setting may be absent.
func NewValidateFxOptions() fx.Option {
	return fx.Options(
		catalogFxOptions(),
		fx.Provide(NewValidateUseCase),
	)
}

// NewVocabularyFxOptions launches the plugins with the application, so the catalog holds their sentences;
// it reads their sentences before any settings and never checks the settings.
func NewVocabularyFxOptions() fx.Option {
	return fx.Options(
		catalogFxOptions(),
		plugin.WithoutSettings(),
		fx.Provide(NewVocabularyUseCase),
	)
}

// NewServerFxOptions is what the web server runs on: the plugins launched with their settings checked,
// never configured, and every use case the API calls. The graph must also hold a service.ExecutionService,
// a service.RunnerFactory and the discovery service, which the command adds.
func NewServerFxOptions() fx.Option {
	return fx.Options(
		catalogFxOptions(),
		fx.Provide(
			NewValidateUseCase,
			NewVocabularyUseCase,
			NewCreateExecutionUseCase,
			NewCancelExecutionUseCase,
			NewDeleteExecutionUseCase,
			NewListExecutionsUseCase,
			NewGetExecutionUseCase,
			NewListFeaturesUseCase,
			NewListScenariosUseCase,
			NewGetScenarioUseCase,
			NewSubscribeEventsUseCase,
			NewReadScenarioLogUseCase,
			NewReadScenarioTraceUseCase,
			NewGetInfoUseCase,
			NewGetConfigurationUseCase,
			NewListPluginsUseCase,
			func() service.EventEncoder { return encodeExecutionChange },
		),
	)
}
