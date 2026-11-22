package workflow

import (
	"context"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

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
	FileIsStagedWith(ctx context.Context, path string, content notation.DocString) (context.Context, error)
	// VersionIsStaged implements the `Given the <ecosystem> version [in {{.path}}] is
	// staged as {{.version}}` sentences: the version eco sets in the manifest at path,
	// or in the ecosystem's root manifest when path is "".
	VersionIsStaged(ctx context.Context, eco Ecosystem, path, version string) (context.Context, error)

	// CommitIsPushed implements `When a commit is pushed`: the staged changes go to the
	// branch the scenario works on.
	CommitIsPushed(ctx context.Context) (context.Context, error)
	// MergeRequestIsOpenedInto implements `When a merge request is opened into {{.target}}`,
	// from the branch the scenario works on.
	MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error)
}

// Ecosystem names the version a staging sentence sets, and so the manifest it edits.
type Ecosystem string

// The ecosystems a staging sentence names.
const (
	// EcosystemNPM is the "version" of an npm package.json.
	EcosystemNPM Ecosystem = "npm"
	// EcosystemMaven is the project version of a Maven pom.xml.
	EcosystemMaven Ecosystem = "maven"
	// EcosystemGo is the go directive of a go.mod.
	EcosystemGo Ecosystem = "go"
	// EcosystemGoToolchain is the toolchain directive of a go.mod.
	EcosystemGoToolchain Ecosystem = "go toolchain"
)
