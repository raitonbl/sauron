// Package github is the built-in GitHub provider: a Repository and CI on a GitHub repository.
package github

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

const providerName = "github"

var (
	ErrNoProject   = errors.New(providerName + ": no project: the scenario needs `Given the project …` first")
	ErrUnsupported = errors.New(providerName + ": not supported")
)

var errStages = fmt.Errorf("%w: GitHub jobs have no stage", ErrUnsupported)

// A manual job on GitHub waits on an approval, which takes none.
var errApprovalVariables = fmt.Errorf("%w: approving a deployment takes no variables", ErrUnsupported)

type Repository struct {
	*lifecycle.Worktree

	client *gh.Client
	state  *state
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
	r := &Repository{client: client, state: &state{}}
	r.Worktree = lifecycle.NewWorktree(providerName, host{r}, shared)
	return r
}

// Cleanup undoes what the scenario created, the last first: it cancels the runs still
// in progress and deletes the branches it created, and closes the pull requests it
// opened when opts asks for it. The CI shares it, with the repository's state.
func (r *Repository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return r.state.undo.Run(ctx, opts)
}

func NewCI(client *gh.Client, downloads *http.Client, shared service.CIState, opts ...expect.Option) *CI {
	c := &CI{Repository: NewRepository(client, shared), downloads: downloads}
	c.Runs = lifecycle.NewRunsWithFinder[int64, search](providerName, finder{c}, shared)
	c.Expectations = expect.New[int64](providerName, c.Runs, source{c}, shared, append([]expect.Option{
		expect.WithoutStages(errStages),
		expect.WithoutTriggerVariables(errApprovalVariables),
	}, opts...)...)
	return c
}

func collect[T any](pages iter.Seq2[T, error]) ([]T, error) {
	var all []T
	for v, err := range pages {
		if err != nil {
			return nil, err
		}
		all = append(all, v)
	}
	return all, nil
}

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
