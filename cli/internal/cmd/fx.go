package cmd

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/console"
	"github.com/raitonbl/sauron/cli/internal/execution"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

type graphOption func(*graphOptions)

type graphOptions struct {
	execution []execution.Option
	server    bool
}

// The plugins' mode; by default they launch with their settings checked and are never configured.
func withPlugins(opts ...plugin.Option) graphOption {
	return func(o *graphOptions) { o.execution = append(o.execution, execution.WithPlugins(opts...)) }
}

func withStepGroups(groups *procgroup.Registry) graphOption {
	return func(o *graphOptions) { o.execution = append(o.execution, execution.WithStepGroups(groups)) }
}

// The web server, whose service.Runner runs each execution in a graph of its own.
func asServer() graphOption {
	return func(o *graphOptions) { o.server = true }
}

// Every command's graph: the modules', composed.
func newFxOption(opts ...graphOption) fx.Option {
	var o graphOptions
	for _, opt := range opts {
		opt(&o)
	}
	if !o.server {
		return execution.NewFxOption(o.execution...)
	}
	return fx.Options(
		// The scheduler is built first so that its stop, which waits for the cancelled runs, comes last: the
		// plugins are closed before that wait, which may outlast the stop deadline.
		fx.Invoke(func(service.ExecutionService) {}),
		execution.NewFxOption(append(o.execution, execution.WithStore(), execution.WithRunner(newExecutionRunner))...),
		project.NewFxOption(project.WithVanishedCleanup()),
		console.NewFxOption(),
	)
}
