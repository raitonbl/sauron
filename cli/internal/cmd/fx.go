package cmd

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/service/runner"
	"github.com/raitonbl/sauron/cli/internal/service/scheduler"
	"github.com/raitonbl/sauron/cli/internal/usecase"
	"github.com/raitonbl/sauron/cli/internal/web"
)

// In every graph. Launches the plugins, checking their settings unless pluginOpts say otherwise.
func catalogGraph(pluginOpts ...plugin.Option) fx.Option {
	return fx.Options(integration.NewFxOption(), plugin.NewFxOption(pluginOpts...), usecase.NewFxOption())
}

// Shared by run and by each server execution; configures the plugins on start.
func scenarioGraph(groups *process.Groups) fx.Option {
	return fx.Options(
		catalogGraph(plugin.WithConfigure()), fx.Supply(groups), discovery.NewFxOption(), runner.NewFxOption(),
	)
}

func runGraph(groups *process.Groups) fx.Option {
	return fx.Options(scenarioGraph(groups), scheduler.NewFxOption())
}

// Never configures the plugins: a required sensitive setting may be absent.
func validateGraph() fx.Option {
	return fx.Options(catalogGraph(), discovery.NewFxOption())
}

func vocabularyGraph() fx.Option {
	return catalogGraph(plugin.WithoutSettings())
}

func serverGraph(groups *process.Groups) fx.Option {
	return fx.Options(
		// The scheduler is built first so that its stop, which waits for the cancelled runs, comes last: the plugins
		// are closed before that wait, which may outlast the stop deadline.
		fx.Invoke(func(service.ExecutionService) {}),
		catalogGraph(),
		fx.Supply(groups),
		discovery.NewFxOption(),
		scheduler.NewFxOption(),
		fx.Provide(newExecutionRunner, newWebMask),
		web.NewFxOption(),
	)
}

func newWebMask(m *config.SecretMask) web.MaskSecrets {
	return m.Mask
}
