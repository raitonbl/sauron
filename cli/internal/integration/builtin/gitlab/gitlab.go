// Package gitlab is the built-in GitLab provider: a Repository on a GitLab project
// and CI, the GitLab CI of `$ref: repository`.
package gitlab

import (
	"context"
	"errors"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/expect"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/runs"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/undo"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/worktree"
)

var (
	// ErrNoProject is returned by a sentence that needs the project before the
	// scenario named it.
	ErrNoProject = errors.New("gitlab: no project: the scenario needs `Given the project …` first")
	// ErrUnsupported is returned by a sentence GitLab cannot carry out.
	ErrUnsupported = errors.New("gitlab: not supported")
)

type Repository struct {
	*worktree.Worktree

	client *gl.Client
	state  *State
}

// CI embeds the scenario's *Repository, so the CI and the repository share the
// worktree, the client and the provider's state.
type CI struct {
	*Repository
	expect.Expectations[int64]
	*runs.Tracker[int64, search]
}

func NewRepository(client *gl.Client, shared provider.RepositoryState) *Repository {
	r := &Repository{client: client, state: &State{}}
	r.Worktree = worktree.New(host{r}, shared, worktree.Config{Prefix: "gitlab"})
	return r
}

// Cleanup undoes what the scenario created, the last first: it cancels the pipelines
// still running and deletes the branches it created, and closes the merge requests it
// opened when opts asks for it. The CI shares it, with the repository's state.
func (r *Repository) Cleanup(ctx context.Context, opts undo.Options) error {
	return r.state.undo.Run(ctx, opts)
}

func NewCI(client *gl.Client, shared provider.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.Tracker = runs.NewWithFinder[int64, search](finder{c}, shared, runs.Config{Prefix: "gitlab"})
	c.Expectations = expect.New[int64]("gitlab", c.Tracker, source{c})
	return c
}
