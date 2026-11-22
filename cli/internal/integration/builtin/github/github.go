// Package github is the built-in GitHub provider: a Repository on a GitHub repository
// and CI, the GitHub Actions of `$ref: repository`.
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/cli/internal/kit/runs"
	"github.com/delfimarime/hecate/cli/internal/kit/worktree"
	"github.com/delfimarime/hecate/cli/internal/workflow"
)

var (
	// ErrNoProject is returned by a sentence that needs the project before the
	// scenario named it.
	ErrNoProject = errors.New("github: no project: the scenario needs `Given the project …` first")
	// ErrUnsupported is returned by a sentence GitHub cannot carry out.
	ErrUnsupported = errors.New("github: not supported")
	// ErrNotMet is returned by an expectation that does not hold.
	ErrNotMet = expect.ErrNotMet
)

// errStages is returned by a jobs table that checks a stage: GitHub jobs have none.
var errStages = fmt.Errorf("%w: GitHub jobs have no stage", ErrUnsupported)

// errApprovalVariables is returned by triggering a job with the variables: a manual job
// on GitHub waits on an approval, which takes none.
var errApprovalVariables = fmt.Errorf("%w: approving a deployment takes no variables", ErrUnsupported)

type Repository struct {
	*worktree.Worktree

	client *gh.Client
	state  *State
}

// CI embeds the scenario's *Repository, so the CI and the repository share the
// worktree, the client and the provider's state.
type CI struct {
	*Repository
	expect.Expectations
	*runs.Tracker[int64, trigger]
}

func NewRepository(client *gh.Client, shared workflow.RepositoryState) *Repository {
	r := &Repository{client: client, state: &State{}}
	r.Worktree = worktree.New(host{r}, shared, worktree.Config{Prefix: "github"})
	return r
}

// Cleanup undoes what the scenario created, the last first: it cancels the runs still
// in progress, closes the pull requests it opened and deletes the branches it created.
// The CI shares it, with the repository's state.
func (r *Repository) Cleanup(ctx context.Context) error {
	return r.state.undo.Run(ctx)
}

func NewCI(client *gh.Client, shared workflow.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.Expectations = expect.New("github", source{c},
		expect.WithoutStages(errStages),
		expect.WithoutTriggerVariables(errApprovalVariables),
	)
	c.Tracker = runs.NewWithFinder[int64, trigger](finder{c}, shared, runs.Config{Prefix: "github"})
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
