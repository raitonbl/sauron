package vocabulary

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/integration"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
)

// NewFxOptions provides the vocabulary use case as usecase.UseCase[Request, *Result].
// The plugins launch with the application, so the catalog holds their sentences.
func NewFxOptions() fx.Option {
	return fx.Options(
		integration.NewFxOptions(),
		plugin.NewFxOptions(),
		fx.Provide(NewUseCase),
	)
}
