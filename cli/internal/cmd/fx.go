package cmd

import (
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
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
	store     bool
	// The server's graph without its web server and web API.
	noHTTP bool
}

// The plugins' mode; by default they launch with their settings checked and are never configured.
func withPlugins(opts ...plugin.Option) graphOption {
	return func(o *graphOptions) { o.execution = append(o.execution, execution.WithPlugins(opts...)) }
}

func withStepGroups(groups *procgroup.Registry) graphOption {
	return func(o *graphOptions) { o.execution = append(o.execution, execution.WithStepGroups(groups)) }
}

// The web server, whose service.Runner runs each execution in a graph of its own, and the store that keeps the
// executions.
func asServer() graphOption {
	return func(o *graphOptions) { o.server, o.store = true, true }
}

// The server's executions and their store, with no web server: a run of a project in the command's own process,
// kept in home as the server keeps it. It holds home's lock while it runs.
func asRecorder() graphOption {
	return func(o *graphOptions) { o.server, o.store, o.noHTTP = true, true, true }
}

// The server's graph with no store: two processes on one home would share the store's files, so sauron mcp keeps no
// execution.
func asStdioServer() graphOption {
	return func(o *graphOptions) { o.server = true }
}

// Every command's graph: the modules', composed.
func newFxOption(opts ...graphOption) fx.Option {
	var o graphOptions
	for _, opt := range opts {
		opt(&o)
	}
	if !o.server {
		// The console's use cases only provide, so a command that reads none builds none; config view reads one.
		return fx.Options(execution.NewFxOption(o.execution...), consoleusecase.NewFxOption())
	}
	executionOpts := append(o.execution, execution.WithRunner(newExecutionRunner))
	var projectOpts []project.Option
	if o.store {
		executionOpts = append(executionOpts, execution.WithStore())
		// The cleanup deletes kept executions only.
		projectOpts = append(projectOpts, project.WithVanishedCleanup())
	}
	web := console.NewFxOption()
	if o.noHTTP {
		web = consoleusecase.NewFxOption()
	}
	return fx.Options(
		// The scheduler is built first so that its stop, which waits for the cancelled runs, comes last: the
		// plugins are closed before that wait, which may outlast the stop deadline.
		fx.Invoke(func(service.ExecutionService) {}),
		execution.NewFxOption(executionOpts...),
		project.NewFxOption(projectOpts...),
		web,
	)
}
