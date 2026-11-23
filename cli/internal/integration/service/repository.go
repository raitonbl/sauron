package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// ErrUnknownEcosystem is returned when a package sentence names an ecosystem with no
// package registry.
var ErrUnknownEcosystem = errors.New("service: unknown package ecosystem")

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
	// Project implements `Given the project "{string}"`: the project on the repository.
	Project(ctx context.Context, project string) (context.Context, error)

	// MergeRequestIsOpen implements `And the merge request {int} is open`.
	MergeRequestIsOpen(ctx context.Context, id int) (context.Context, error)
	// Branch implements `And the branch "{string}"`: an existing branch, used in place.
	Branch(ctx context.Context, branch string) (context.Context, error)
	// NewBranch implements `And a new branch "{string}" based on "{string}"`.
	NewBranch(ctx context.Context, name, base string) (context.Context, error)
	// NewBranchMatching implements `And a new branch matching "{glob}" based on "{string}"`:
	// a new branch named from a glob.
	NewBranchMatching(ctx context.Context, glob step.Glob, base string) (context.Context, error)

	// The staging sentences read the files they change from the branch the scenario works
	// on, or from its base for a new branch, so the branch must be named before them.

	// FileIsStagedWith implements `Given the file "{string}" is staged with {docstring}`.
	FileIsStagedWith(ctx context.Context, path string, content step.DocString) (context.Context, error)
	// VersionIsStaged implements the `Given the <ecosystem> version [in "{string}"] is
	// staged as "{string}"` sentences: the version eco sets in the manifest at path,
	// or in the ecosystem's root manifest when path is "".
	VersionIsStaged(ctx context.Context, eco Ecosystem, path, version string) (context.Context, error)

	// CommitIsPushed implements `When a commit is pushed`: the staged changes go to the
	// branch the scenario works on.
	CommitIsPushed(ctx context.Context) (context.Context, error)
	// MergeRequestIsOpenedInto implements `When a merge request is opened into "{string}"`,
	// from the branch the scenario works on.
	MergeRequestIsOpenedInto(ctx context.Context, into string) (context.Context, error)
}

// Ecosystem names the version a staging sentence sets, and so the manifest it edits, or
// the registry a package sentence reads.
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

// PackageEcosystems are the ecosystems that have a package registry, the ones a package
// sentence names.
var PackageEcosystems = []Ecosystem{EcosystemMaven, EcosystemNPM}

// UnmarshalText reads a package sentence's ecosystem, one of PackageEcosystems.
func (e *Ecosystem) UnmarshalText(text []byte) error {
	if !slices.Contains(PackageEcosystems, Ecosystem(text)) {
		return fmt.Errorf("%w: %q", ErrUnknownEcosystem, text)
	}
	*e = Ecosystem(text)
	return nil
}
