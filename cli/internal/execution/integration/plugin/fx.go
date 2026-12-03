package plugin

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type Option func(*fxOptions)

type fxOptions struct {
	stages registryStages
}

func NewFxOption(opts ...Option) fx.Option {
	var o fxOptions
	for _, opt := range opts {
		opt(&o)
	}
	graph := fx.Options(
		fx.Provide(
			newHCLogger,
			newLauncher,
			fx.Annotate(newHookedGrpcRegistry(o.stages), fx.As(fx.Self()), fx.As(new(service.PluginService))),
		),
		integration.AsSentenceSource(func(r *grpcRegistry) *grpcRegistry { return r }),
	)
	if o.stages.configure {
		// Nothing else in the graph may need the registry.
		return fx.Options(graph, fx.Invoke(func(*grpcRegistry) {}))
	}
	return graph
}

// The plugins launch and give their capabilities only: no setting is checked, no variable read,
// nothing added to the mask and no plugin configured.
func WithoutSettings() Option {
	return func(o *fxOptions) { o.stages.skipSettings = true }
}

// Configures every plugin on start; builds the registry even when nothing else needs it.
func WithConfigure() Option {
	return func(o *fxOptions) { o.stages.configure = true }
}

// Appends the registry's hooks itself rather than through fx.OnStart and fx.OnStop, whose hooks all
// bear one function name: the server graph's stop-order test tells the registry's stop by its name.
func newHookedGrpcRegistry(settings registryStages) func(fx.Lifecycle, grpcRegistryParams) (*grpcRegistry, error) {
	return func(lc fx.Lifecycle, in grpcRegistryParams) (*grpcRegistry, error) {
		r, err := newGrpcRegistry(in, settings)
		if err != nil {
			return nil, err
		}
		lc.Append(fx.Hook{OnStart: r.start, OnStop: r.stop})
		return r, nil
	}
}
