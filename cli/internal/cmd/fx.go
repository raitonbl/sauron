package cmd

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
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

// catalogGraph is in every graph: the catalog, the plugins launched with their settings checked, every use case and the encoder.
func catalogGraph() fx.Option {
	return fx.Options(integration.NewFxOption(), plugin.NewFxOption(), usecase.NewFxOption())
}

// scenarioGraph runs scenarios: run's graph and each execution's. It traces, and it configures the plugins before any scenario.
// Its steps' process groups go in groups, the process's one value.
func scenarioGraph(groups *process.Groups) fx.Option {
	return fx.Options(
		catalogGraph(), fx.Supply(groups), telemetry.WithTracing(), plugin.WithConfigure(), discovery.NewFxOption(), runner.NewFxOption(),
	)
}

func runGraph(groups *process.Groups) fx.Option {
	return fx.Options(scenarioGraph(groups), scheduler.NewFxOption())
}

// validateGraph never configures the plugins: a required sensitive setting may be absent.
func validateGraph() fx.Option {
	return fx.Options(catalogGraph(), discovery.NewFxOption())
}

func vocabularyGraph() fx.Option {
	return fx.Options(catalogGraph(), plugin.WithoutSettings())
}

// serverGraph hands groups to the execution runner, which runs each execution's steps in it.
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

func newWebMask(m *config.SecretMask) web.Mask {
	return m.Mask
}
