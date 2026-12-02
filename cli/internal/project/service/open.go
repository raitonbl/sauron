package service

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// The command line's: cmd calls them before its graph exists, so that the project's types reach the configuration
// before the plugins declare their sentences.

// A folder (a local project; its index is optional on the command line), or a .feature file: its folder as a
// project with Name "" and no index read.
func OpenLocal(path string, cfg config.Configuration) (*service.ProjectSource, error) {
	return nil, errNotImplemented
}

// The Git project of home with exactly this URI and sub-path when one is added: fetch ref (the project's own when
// ref is ""), with no reset, and a worktree at that commit in a temporary folder; release removes the worktree and
// the folder. Otherwise a clone into a temporary folder at ref ("main" when ""), removed by release.
func OpenGit(ctx context.Context, cfg config.Configuration, uri, ref, subPath string) (*service.ProjectSource, error) {
	return nil, errNotImplemented
}
