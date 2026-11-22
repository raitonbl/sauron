// Package gitlab is the built-in GitLab provider: a Repository on a GitLab project
// and CI, the GitLab CI of `$ref: repository`.
package gitlab

import (
	"context"
	"errors"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

var (
	// ErrNoProject is returned by a sentence that needs the project before the
	// scenario named it.
	ErrNoProject = errors.New("gitlab: no project: the scenario needs `Given the project …` first")
	// ErrUnsupported is returned by a sentence GitLab cannot carry out.
	ErrUnsupported = errors.New("gitlab: not supported")
)

type Repository struct {
	*lifecycle.Worktree

	client *gl.Client
	state  *State
}

// CI embeds the scenario's *Repository, so the CI and the repository share the
// worktree, the client and the provider's state.
type CI struct {
	*Repository
	expect.Expectations[int64]
	*lifecycle.Runs[int64, search]
}

func NewRepository(client *gl.Client, shared service.RepositoryState) *Repository {
	r := &Repository{client: client, state: &State{}}
	r.Worktree = lifecycle.NewWorktree(host{r}, shared, lifecycle.WorktreeConfig{Prefix: "gitlab"})
	return r
}

// Cleanup undoes what the scenario created, the last first: it cancels the pipelines
// still running and deletes the branches it created, and closes the merge requests it
// opened when opts asks for it. The CI shares it, with the repository's state.
func (r *Repository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return r.state.undo.Run(ctx, opts)
}

func NewCI(client *gl.Client, shared service.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.Runs = lifecycle.NewRunsWithFinder[int64, search](finder{c}, shared, lifecycle.RunsConfig{Prefix: "gitlab"})
	c.Expectations = expect.New[int64]("gitlab", c.Runs, source{c})
	return c
}
