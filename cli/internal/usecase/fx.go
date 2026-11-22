package usecase

import (
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/integration/plugin"
)

// NewRunFxOptions provides the run use case as UseCase[RunRequest, *RunResult], with the
// integration.Initializer that binds every scenario's steps, and launches and configures
// the declared plugins with the application, so a plugin that does not start or refuses
// its settings fails the run before any scenario.
func NewRunFxOptions() fx.Option {
	return fx.Options(
		integration.NewFxOptions(),
		plugin.NewFxOptions(),
		plugin.WithConfigure(),
		fx.Provide(NewRunUseCase),
	)
}

// NewValidateFxOptions provides the validate use case as UseCase[ValidateRequest, *ValidateResult]. The
// use case takes the catalog, read once the plugins have launched with the
// application, so a plugin's sentence the configuration cannot resolve, such as one
// with an undefined custom type, fails validate.
func NewValidateFxOptions() fx.Option {
	return fx.Options(
		integration.NewFxOptions(),
		plugin.NewFxOptions(),
		fx.Provide(NewValidateUseCase),
	)
}

// NewVocabularyFxOptions provides the vocabulary use case as UseCase[VocabularyRequest, *VocabularyResult].
// The plugins launch with the application, so the catalog holds their sentences.
func NewVocabularyFxOptions() fx.Option {
	return fx.Options(
		integration.NewFxOptions(),
		plugin.NewFxOptions(),
		fx.Provide(NewVocabularyUseCase),
	)
}
