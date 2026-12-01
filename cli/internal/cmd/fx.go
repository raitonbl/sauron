package cmd

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/service/runner"
	"github.com/raitonbl/sauron/cli/internal/service/scheduler"
	"github.com/raitonbl/sauron/cli/internal/usecase"
	"github.com/raitonbl/sauron/cli/internal/web"
)

type graphOption func(*graphOptions)

type graphOptions struct {
	plugins []plugin.Option
	groups  *procgroup.Registry
	server  bool
}

// The plugins' mode; by default they launch with their settings checked and are never configured.
func withPlugins(opts ...plugin.Option) graphOption {
	return func(o *graphOptions) { o.plugins = opts }
}

func withStepGroups(groups *procgroup.Registry) graphOption {
	return func(o *graphOptions) { o.groups = groups }
}

// The web server, whose service.Runner runs each execution in a graph of its own.
func asServer() graphOption {
	return func(o *graphOptions) { o.server = true }
}

// Every command's graph: fx builds only what the command asks for, so the options carry only what cannot coexist or
// must be built.
func newFxOption(opts ...graphOption) fx.Option {
	var o graphOptions
	for _, opt := range opts {
		opt(&o)
	}
	graph := fx.Options(
		integration.NewFxOption(),
		plugin.NewFxOption(o.plugins...),
		usecase.NewFxOption(),
		discovery.NewFxOption(),
		scheduler.NewFxOption(),
	)
	if o.groups != nil {
		graph = fx.Options(graph, fx.Supply(o.groups))
	}
	if o.server {
		return fx.Options(
			// The scheduler is built first so that its stop, which waits for the cancelled runs, comes last: the
			// plugins are closed before that wait, which may outlast the stop deadline.
			fx.Invoke(func(service.ExecutionService) {}),
			graph,
			fx.Provide(newExecutionRunner, newWebMask, newWebConfig),
			web.NewFxOption(),
		)
	}
	return fx.Options(graph, runner.NewFxOption())
}

func newWebMask(m *config.SecretMask) web.MaskSecrets {
	return m.Mask
}

func newWebConfig(cfg config.Configuration) web.Config {
	return web.Config{Port: cfg.Web.Port}
}
