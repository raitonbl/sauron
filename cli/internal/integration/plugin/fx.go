package plugin

import (
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/integration"
)

// No settings are sent.
func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			newHCLogger,
			newLauncher,
			newGrpcRegistry,
		),
		integration.AsSource(func(r *grpcRegistry) *grpcRegistry { return r }),
	)
}

// Configures every plugin once all have launched, before any scenario. It builds the
// grpcRegistry even when nothing else in the graph needs it.
func WithConfigure() fx.Option {
	return fx.Options(
		fx.Supply(configureOnStart(true)),
		fx.Invoke(func(*grpcRegistry) {}),
	)
}
