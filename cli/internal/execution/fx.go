// Package execution runs Gherkin scenarios: it parses and validates them, schedules executions and keeps their state.
package execution

import (
	"path/filepath"

	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/execution/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/execution/service/runner"
	"github.com/raitonbl/sauron/cli/internal/execution/service/scheduler"
	"github.com/raitonbl/sauron/cli/internal/execution/service/store"
	"github.com/raitonbl/sauron/cli/internal/execution/usecase"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

type Option func(*options)

type options struct {
	plugins []plugin.Option
	groups  *procgroup.Registry
	store   bool
	runner  any
}

// The plugins' mode; by default they launch with their settings checked and are never configured.
func WithPlugins(opts ...plugin.Option) Option {
	return func(o *options) { o.plugins = opts }
}

func WithStepGroups(groups *procgroup.Registry) Option {
	return func(o *options) { o.groups = groups }
}

// The server's: executions are kept in <home>/executions, recovered at start and pruned.
func WithStore() Option {
	return func(o *options) { o.store = true }
}

// The service.Runner from constructor, in place of the runner that runs a plan in this graph.
func WithRunner(constructor any) Option {
	return func(o *options) { o.runner = constructor }
}

// fx builds only what the command asks for, so the options carry only what cannot coexist or must be built.
func NewFxOption(opts ...Option) fx.Option {
	var o options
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
	if o.store {
		graph = fx.Options(graph, fx.Provide(newStore))
	}
	if o.runner != nil {
		return fx.Options(graph, fx.Provide(o.runner))
	}
	return fx.Options(graph, runner.NewFxOption())
}

func newStore(cfg config.Configuration) *store.Store {
	return store.New(filepath.Join(cfg.Home, "executions"))
}
