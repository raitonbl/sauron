package validate

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
)

// NewFxOptions provides the validate use case as usecase.UseCase[Request, *Result]. The
// use case takes the plugins, which start with the application, so a plugin's sentence
// the configuration cannot resolve, such as one with an undefined custom type, fails
// validate.
func NewFxOptions() fx.Option {
	return fx.Options(
		plugin.NewFxOptions(),
		fx.Provide(NewUseCase),
	)
}
