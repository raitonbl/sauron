package plugin

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/integration"
)

// NewFxOptions provides the GrpcRegistry, which launches the declared plugins with the
// application, as the integration.Source of their sentences; no settings are sent.
func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			newHCLogger,
			newLauncher,
			newGrpcRegistry,
		),
		integration.AsSource(func(r *GrpcRegistry) *GrpcRegistry { return r }),
	)
}

// WithConfigure makes a graph that has NewFxOptions also configure every plugin once
// all have launched, before any scenario, so their operations can run. It builds the
// GrpcRegistry even when nothing else in the graph needs it.
func WithConfigure() fx.Option {
	return fx.Options(
		fx.Supply(configuring(true)),
		fx.Invoke(func(*GrpcRegistry) {}),
	)
}
