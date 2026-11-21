package workflow

import (
	"context"

	"github.com/cucumber/godog"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

type RepositoryFactory interface {
	New(plugin.State) (Repository, error)
}

// Repository is the one Git host every scenario works on, GitLab or GitHub: the
// project, the branch the scenario works on, its merge request, its staged changes and
// the Git events (pushes, merge requests) it causes. It writes the GitRef of what it
// did to the scenario's State, where the engine reads it.
//
// The branch is context: at most one of Branch, NewBranch and NewBranchMatching, or,
// when none is given, the source branch of the merge request MergeRequestIsOpen names.
// A new branch is created lazily, by the commit or the merge request that needs it,
// so a scenario that fails before its action leaves no branch behind.
type Repository interface {
	// Project implements `Given the project {{.project}}`: the project on the repository.
	Project(ctx context.Context, project string) (context.Context, error)

	// MergeRequestIsOpen implements `And the merge request {{.id}} is open`.
	MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error)
	// Branch implements `And the branch {{.branch}}`: an existing branch, used in place.
	Branch(ctx context.Context, branch string) (context.Context, error)
	// NewBranch implements `And a new branch {{.name}} based on {{.base}}`.
	NewBranch(ctx context.Context, name, base string) (context.Context, error)
	// NewBranchMatching implements `And a new branch matching {{.pattern}} based on {{.base}}`:
	// a new branch named from a glob pattern.
	NewBranchMatching(ctx context.Context, pattern, base string) (context.Context, error)

	// The staging sentences read the files they change from the branch the scenario works
	// on, or from its base for a new branch, so the branch must be named before them.

	// FileIsStagedWith implements `Given the file {{.path}} is staged with:` and its doc string.
	FileIsStagedWith(ctx context.Context, path string, content *godog.DocString) (context.Context, error)
	// NpmPackageVersionIsStagedAs implements `Given the npm package version is staged as {{.version}}`.
	NpmPackageVersionIsStagedAs(ctx context.Context, version string) (context.Context, error)
	// NpmPackageVersionInIsStagedAs implements
	// `Given the npm package version in {{.path}} is staged as {{.version}}`.
	NpmPackageVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error)
	// MavenProjectVersionIsStagedAs implements `Given the maven project version is staged as {{.version}}`.
	MavenProjectVersionIsStagedAs(ctx context.Context, version string) (context.Context, error)
	// MavenProjectVersionInIsStagedAs implements
	// `Given the maven project version in {{.path}} is staged as {{.version}}`.
	MavenProjectVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error)
	// GoVersionIsStagedAs implements `Given the go version is staged as {{.version}}`: the
	// go directive of the root go.mod.
	GoVersionIsStagedAs(ctx context.Context, version string) (context.Context, error)
	// GoVersionInIsStagedAs implements `Given the go version in {{.path}} is staged as {{.version}}`.
	GoVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error)
	// GoToolchainIsStagedAs implements `Given the go toolchain is staged as {{.version}}`: the
	// toolchain directive of the root go.mod.
	GoToolchainIsStagedAs(ctx context.Context, version string) (context.Context, error)
	// GoToolchainInIsStagedAs implements `Given the go toolchain in {{.path}} is staged as {{.version}}`.
	GoToolchainInIsStagedAs(ctx context.Context, path, version string) (context.Context, error)

	// CommitIsPushed implements `When a commit is pushed`: the staged changes go to the
	// branch the scenario works on.
	CommitIsPushed(ctx context.Context, params *godog.Table) (context.Context, error)
	// MergeRequestIsOpenedInto implements `When a merge request is opened into {{.target}}`,
	// from the branch the scenario works on.
	MergeRequestIsOpenedInto(ctx context.Context, into string, params *godog.Table) (context.Context, error)
}
