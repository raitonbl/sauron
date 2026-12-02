// Package service holds the projects of <home>/projects: local folders and the Git clones Sauron added.
package service

import (
	"context"
	"errors"

	"github.com/raitonbl/sauron/cli/internal/project/model"
)

// Console calls it from another module, so it is an interface.
type ProjectService interface {
	// Every project, by name. Description and tags of a local project are read live from its index.
	List(ctx context.Context) ([]model.Summary, error)
	// execservice.ErrProjectNotFound when name is not a project.
	Get(ctx context.Context, name string) (model.Summary, error)
	// Clones req.URI into <home>/projects/<req.Name>, fetches and resets to req.Ref, checks req.SubPath is a folder
	// of it, writes the marker. ErrNameTaken when the folder exists; git's error wrapped in git.ErrGit.
	Add(ctx context.Context, req AddRequest) (model.Summary, error)
	// Fetches ref, resets the clone to it, then records it in the marker; a failed fetch keeps the old ref.
	// ErrNotGit for a local project.
	UpdateRef(ctx context.Context, name, ref string) (model.Summary, error)
	// Fetches the Git project's ref and hard-resets its clone to it; returns the commit, "" for a local project.
	Fetch(ctx context.Context, name string) (string, error)
	// execservice.ExecutionService.RemoveProject(name, then), where then deletes, under the clone's lock for a Git
	// project, the folder. execservice.ErrProjectRunning when one of its executions runs.
	Remove(ctx context.Context, name string) error
	// The bytes of file, a name directly in the project (a feature file, the index, the values file), read through
	// its root, non-blocking, at most 1 MiB (ErrFileTooLarge). At commit for a Git project (ErrCommitChanged).
	ReadFile(ctx context.Context, name, commit, file string) ([]byte, error)
	// Clones uri at ref into a temporary folder with no working tree, lists its folders, removes it.
	Browse(ctx context.Context, uri, ref string) (model.Tree, error)
}

type AddRequest struct {
	URI, Ref, SubPath, Name, Description string
	Tags                                 []string
}

var (
	ErrNameTaken    = errors.New("project: name taken")
	ErrNotGit       = errors.New("project: not a Git project")
	ErrFileTooLarge = errors.New("project: the file is larger than 1 MiB")
	// Add's or UpdateRef's sub-path is not a folder at the ref.
	ErrSubPathNotFound = errors.New("project: the sub-path is not a folder at the ref")
	// The file exists but cannot be opened inside the project, as a link that leads out of it.
	ErrFileUnreadable = errors.New("project: the file cannot be opened inside the project")
)
