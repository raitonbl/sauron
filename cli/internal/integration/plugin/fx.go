package plugin

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/integration"
)

// No settings are sent.
func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			newHCLogger,
			newLauncher,
			newGrpcRegistry,
			func(r *grpcRegistry) Descriptors { return r.descriptors },
		),
		integration.AsSource(func(r *grpcRegistry) *grpcRegistry { return r }),
	)
}

// The graph launches the plugins and reads their capabilities only: it neither checks
// their settings nor reads a variable of theirs, adds nothing to the mask and configures
// none.
func WithoutSettings() fx.Option {
	return fx.Supply(skipSettingsOnStart(true))
}

// Configures every plugin once all have launched, before any scenario. It builds the
// grpcRegistry even when nothing else in the graph needs it.
func WithConfigure() fx.Option {
	return fx.Options(
		fx.Supply(configureOnStart(true)),
		fx.Invoke(func(*grpcRegistry) {}),
	)
}
