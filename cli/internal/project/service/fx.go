package service

import (
	"go.uber.org/fx"

	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

func NewFxOption() fx.Option {
	return fx.Provide(
		git.New,
		fx.Annotate(newProjectService, fx.As(new(ProjectService)), fx.As(new(execservice.ProjectResolver))),
	)
}

// The server's start hook that deletes the executions of a project whose folder vanished.
// shortcut: registers nothing until the projects are implemented.
func NewVanishedCleanupFxOption() fx.Option {
	return fx.Options()
}
