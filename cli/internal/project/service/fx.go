package service

import (
	"go.uber.org/fx"

	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

func NewFxOption() fx.Option {
	return fx.Provide(
		git.New,
		newProjectService,
		func(s *projectService) ProjectService { return s },
		func(s *projectService) execservice.ProjectResolver { return s },
	)
}

// The server's start hook that deletes the executions of a project whose folder vanished. Its hook is appended after
// the execution module's, because the service takes the ExecutionService and fx builds that first.
func NewVanishedCleanupFxOption() fx.Option {
	return fx.Invoke(func(lc fx.Lifecycle, s *projectService) {
		lc.Append(fx.Hook{OnStart: s.removeVanishedExecutions})
	})
}
