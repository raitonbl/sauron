package service

import (
	"context"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

// At most one of Branch, NewBranch and NewBranchMatching; with none, the branch is the
// source branch of the merge request MergeRequestIsOpen names. A new branch is created
// lazily, by the commit or the merge request that needs it, so a scenario that fails
// before its action leaves no branch behind. Each action writes its GitRef to the
// scenario's State, where the engine reads it.
type Repository interface {
	Project(ctx context.Context, project string) (context.Context, error)

	MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error)
	// An existing branch, used in place: its commits stay in its history and it is never
	// deleted.
	Branch(ctx context.Context, branch string) (context.Context, error)
	NewBranch(ctx context.Context, name, base string) (context.Context, error)
	NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error)

	// Staging reads the files it changes from the working branch, or from its base for a
	// new branch: name the branch first.

	FileIsStagedWith(ctx context.Context, path string, content step.DocString) (context.Context, error)
	// An empty path is the ecosystem's root manifest.
	VersionIsStaged(ctx context.Context, eco ManifestEcosystem, path, version string) (context.Context, error)

	CommitIsPushed(ctx context.Context) (context.Context, error)
	MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error)
}

type ManifestEcosystem string

const (
	ManifestEcosystemNPM         ManifestEcosystem = "npm"
	ManifestEcosystemMaven       ManifestEcosystem = "maven"
	ManifestEcosystemGo          ManifestEcosystem = "go"
	ManifestEcosystemGoToolchain ManifestEcosystem = "go toolchain"
)
