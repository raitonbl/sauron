package run

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
)

// NewFxOptions provides the run use case as usecase.UseCase[Request, *Result], and
// launches and configures the declared plugins with the application, so a plugin that
// does not start or refuses its settings fails the run before any scenario.
func NewFxOptions() fx.Option {
	return fx.Options(
		plugin.NewFxOptions(),
		plugin.WithConfigure(),
		fx.Provide(NewUseCase),
	)
}
