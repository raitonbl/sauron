package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var ErrUnknownEcosystem = errors.New("service: unknown ecosystem")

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
	Project(ctx context.Context, project string) (context.Context, error)

	MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error)
	// An existing branch, used in place.
	Branch(ctx context.Context, branch string) (context.Context, error)
	NewBranch(ctx context.Context, name, base string) (context.Context, error)
	NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error)

	// The staging sentences read the files they change from the branch the scenario works
	// on, or from its base for a new branch, so the branch must be named before them.

	FileIsStagedWith(ctx context.Context, path string, content step.DocString) (context.Context, error)
	// The version eco sets in the manifest at path, or in the ecosystem's root manifest when
	// path is "".
	VersionIsStaged(ctx context.Context, eco Ecosystem, path, version string) (context.Context, error)

	// The staged changes go to the branch the scenario works on.
	CommitIsPushed(ctx context.Context) (context.Context, error)
	// From the branch the scenario works on.
	MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error)
}

// Ecosystem is a manifest format a version can be staged in.
type Ecosystem string

const (
	EcosystemNPM         Ecosystem = "npm"
	EcosystemMaven       Ecosystem = "maven"
	EcosystemGo          Ecosystem = "go"
	EcosystemGoToolchain Ecosystem = "go toolchain"
)

// PackageEcosystem is a registry a package can be looked up in.
type PackageEcosystem string

const (
	PackageEcosystemMaven PackageEcosystem = "maven"
	PackageEcosystemNPM   PackageEcosystem = "npm"
)

var PackageEcosystems = []PackageEcosystem{PackageEcosystemMaven, PackageEcosystemNPM}

func (e *PackageEcosystem) UnmarshalText(text []byte) error {
	if !slices.Contains(PackageEcosystems, PackageEcosystem(text)) {
		return fmt.Errorf("%w: %q", ErrUnknownEcosystem, text)
	}
	*e = PackageEcosystem(text)
	return nil
}
