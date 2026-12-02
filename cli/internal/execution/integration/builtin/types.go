package builtin

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

// The split stays in integration/service, for the providers; only integration sees them combined.
type Driver interface {
	service.Engine
	service.Repository
	service.ArtifactSource
	// Undoes what the scenario created on the services, the last first. Branches and runs are
	// always undone; the merge requests only when opts asks for them. An undo that fails does not
	// stop the others; their errors are joined.
	Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error
}

type DriverFactory func(service.CIState) Driver

// The tools and the providers never see each other: they meet only here, the providers
// through service.ArtifactSource.
type Toolkit interface {
	service.Downloader
	service.Checksums
	service.Archives
	service.Artifacts
	service.Packages
	service.Files
	service.Images
	service.Commands
	service.Containers
	// Undoes what the scenario's steps started, such as its containers.
	Cleanup(ctx context.Context) error
}

type ToolkitFactory func(ws *workspace.Workspace, files service.FileState, values service.ValueState, source service.ArtifactSource) Toolkit
