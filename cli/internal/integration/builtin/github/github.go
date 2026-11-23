// Package github is the built-in GitHub provider: a Repository on a GitHub repository
// and CI, the GitHub Actions of `$ref: repository`.
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

var (
	// ErrNoProject is returned by a sentence that needs the project before the
	// scenario named it.
	ErrNoProject = errors.New("github: no project: the scenario needs `Given the project …` first")
	// ErrUnsupported is returned by a sentence GitHub cannot carry out.
	ErrUnsupported = errors.New("github: not supported")
)

// errStages is returned by a jobs table that checks a stage: GitHub jobs have none.
var errStages = fmt.Errorf("%w: GitHub jobs have no stage", ErrUnsupported)

// errApprovalVariables is returned by triggering a job with the variables: a manual job
// on GitHub waits on an approval, which takes none.
var errApprovalVariables = fmt.Errorf("%w: approving a deployment takes no variables", ErrUnsupported)

type Repository struct {
	*lifecycle.Worktree

	client *gh.Client
	state  *State
}

// CI embeds the scenario's *Repository, so the CI and the repository share the
// worktree, the client and the provider's state.
type CI struct {
	*Repository
	expect.Expectations[int64]
	*lifecycle.Runs[int64, search]
	// downloads streams the signed URLs of artifacts, which must not get the token.
	downloads *http.Client
}

func NewRepository(client *gh.Client, shared service.RepositoryState) *Repository {
	r := &Repository{client: client, state: &State{}}
	r.Worktree = lifecycle.NewWorktree(host{r}, shared, lifecycle.WorktreeConfig{Prefix: "github"})
	return r
}

// Cleanup undoes what the scenario created, the last first: it cancels the runs still
// in progress and deletes the branches it created, and closes the pull requests it
// opened when opts asks for it. The CI shares it, with the repository's state.
func (r *Repository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return r.state.undo.Run(ctx, opts)
}

func NewCI(client *gh.Client, downloads *http.Client, shared service.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared), downloads: downloads}
	c.Runs = lifecycle.NewRunsWithFinder[int64, search](finder{c}, shared, lifecycle.RunsConfig{Prefix: "github"})
	c.Expectations = expect.New[int64]("github", c.Runs, source{c},
		expect.WithoutStages(errStages),
		expect.WithoutTriggerVariables(errApprovalVariables),
	)
	return c
}

// isNotFound reports whether a call failed because what it asked for does not exist.
// GitHub says so in an ErrorResponse, except on the endpoints go-github follows
// redirects for, which only carry the status in resp.
func isNotFound(resp *gh.Response, err error) bool {
	if err == nil {
		return false
	}
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return true
	}
	var e *gh.ErrorResponse
	return errors.As(err, &e) && e.Response != nil && e.Response.StatusCode == http.StatusNotFound
}
