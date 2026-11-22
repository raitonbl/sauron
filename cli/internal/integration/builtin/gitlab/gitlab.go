// Package gitlab is the built-in GitLab provider: a Repository on a GitLab project
// and CI, the GitLab CI of `$ref: repository`.
package gitlab

import (
	"context"
	"errors"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/cli/internal/kit/runs"
	"github.com/delfimarime/hecate/cli/internal/kit/worktree"
	"github.com/delfimarime/hecate/cli/internal/workflow"
)

var (
	// ErrNoProject is returned by a sentence that needs the project before the
	// scenario named it.
	ErrNoProject = errors.New("gitlab: no project: the scenario needs `Given the project …` first")
	// ErrUnsupported is returned by a sentence GitLab cannot carry out.
	ErrUnsupported = errors.New("gitlab: not supported")
	// ErrNotMet is returned by an expectation that does not hold.
	ErrNotMet = expect.ErrNotMet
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
	expect.Expectations
	*runs.Tracker[int64, trigger]
}

func NewRepository(client *gl.Client, shared workflow.RepositoryState) *Repository {
	r := &Repository{client: client, state: &State{}}
	r.Worktree = worktree.New(host{r}, shared, worktree.Config{Prefix: "gitlab"})
	return r
}

// Cleanup undoes what the scenario created, the last first: it cancels the pipelines
// still running, closes the merge requests it opened and deletes the branches it
// created. The CI shares it, with the repository's state.
func (r *Repository) Cleanup(ctx context.Context) error {
	return r.state.undo.Run(ctx)
}

func NewCI(client *gl.Client, shared workflow.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.Expectations = expect.New("gitlab", source{c})
	c.Tracker = runs.NewWithFinder[int64, trigger](finder{c}, shared, runs.Config{Prefix: "gitlab"})
	return c
}
