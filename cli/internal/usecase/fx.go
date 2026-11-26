package usecase

import (
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/integration/plugin"
)

func catalogFxOptions() fx.Option {
	return fx.Options(integration.NewFxOptions(), plugin.NewFxOptions())
}

// NewRunFxOptions launches and configures the declared plugins with the application, so a plugin that
// does not start or refuses its settings fails the run before any scenario. Only run traces.
func NewRunFxOptions() fx.Option {
	return fx.Options(
		telemetry.WithTracing(),
		catalogFxOptions(),
		plugin.WithConfigure(),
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
