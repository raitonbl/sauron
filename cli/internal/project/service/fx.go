package service

import (
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

type Option func(*options)

type options struct {
	vanishedCleanup bool
}

// The server's: at start, the executions of a project whose folder vanished are deleted. Builds the service even when
// nothing else needs it.
func WithVanishedCleanup() Option {
	return func(o *options) { o.vanishedCleanup = true }
}

func NewFxOption(opts ...Option) fx.Option {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	graph := fx.Provide(
		git.New,
		func(s *projectService) ProjectService { return s },
		func(s *projectService) execservice.ProjectResolver { return s },
	)
	if o.vanishedCleanup {
		return fx.Options(graph, fx.Provide(newHookedProjectService), fx.Invoke(func(*projectService) {}))
	}
	return fx.Options(graph, fx.Provide(newProjectService))
}

// Its hook is appended after the execution module's, because the service takes the ExecutionService and fx builds
// that first.
func newHookedProjectService(lc fx.Lifecycle, cfg config.Configuration, executions execservice.ExecutionService, client git.Client, logger *zap.Logger) *projectService {
	s := newProjectService(cfg, executions, client, logger)
	lc.Append(fx.Hook{OnStart: s.removeVanishedExecutions})
	return s
}
