package plugin

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/service"
)

type Option func(*fxOptions)

type fxOptions struct {
	registry registrySettings
}

// Without options no settings are sent.
func NewFxOption(opts ...Option) fx.Option {
	var o fxOptions
	for _, opt := range opts {
		opt(&o)
	}
	graph := fx.Options(
		fx.Provide(
			newHCLogger,
			newLauncher,
			fx.Annotate(newHookedGrpcRegistry(o.registry), fx.As(fx.Self()), fx.As(new(service.PluginService))),
		),
		integration.AsSource(func(r *grpcRegistry) *grpcRegistry { return r }),
	)
	if o.registry.configure {
		// Nothing else in the graph may need the registry.
		return fx.Options(graph, fx.Invoke(func(*grpcRegistry) {}))
	}
	return graph
}

// The graph launches the plugins and reads their capabilities only: it neither checks
// their settings nor reads a variable of theirs, adds nothing to the mask and configures
// none.
func WithoutSettings() Option {
	return func(o *fxOptions) { o.registry.skipSettings = true }
}

// Configures every plugin once all have launched, before any scenario. It builds the
// grpcRegistry even when nothing else in the graph needs it.
func WithConfigure() Option {
	return func(o *fxOptions) { o.registry.configure = true }
}

// newHookedGrpcRegistry appends the registry's hooks itself rather than through fx.OnStart and fx.OnStop, whose
// hooks all bear one function name: the server graph's stop-order test tells the registry's stop by its name.
func newHookedGrpcRegistry(settings registrySettings) func(fx.Lifecycle, grpcRegistryParams) (*grpcRegistry, error) {
	return func(lc fx.Lifecycle, in grpcRegistryParams) (*grpcRegistry, error) {
		r, err := newGrpcRegistry(in, settings)
		if err != nil {
			return nil, err
		}
		lc.Append(fx.Hook{OnStart: r.start, OnStop: r.stop})
		return r, nil
	}
}
