// Package github is the built-in GitHub provider: a Repository and CI on a GitHub repository.
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

const providerName = "github"

var (
	errNoProject   = errors.New(providerName + ": no project: the scenario needs `Given the project …` first")
	errUnsupported = errors.New(providerName + ": not supported")
)

var errNoStages = fmt.Errorf("%w: GitHub jobs have no stage", errUnsupported)

var errNoApprovalVariables = fmt.Errorf("%w: approving a deployment takes no variables", errUnsupported)

type Repository struct {
	*lifecycle.Worktree

	client *gh.Client
	state  *state
}

// Shares the embedded Repository's worktree, client and state.
type CI struct {
	*Repository
	expect.Expectations[int64]
	*lifecycle.RunTracker[int64, runQuery]
	// Fetches the artifact URLs GitHub signs; it must not carry the token.
	signedURLClient *http.Client
}

func NewRepository(client *gh.Client, shared service.RepositoryState) *Repository {
	r := &Repository{client: client, state: &state{}}
	r.Worktree = lifecycle.NewWorktree(providerName, worktreeHost{r}, shared)
	return r
}

// Undoes what the scenario created, the last first: cancels runs in progress, deletes its branches,
// and closes its pull requests when opts asks. The CI shares it.
func (r *Repository) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return r.state.undo.Run(ctx, opts)
}

func NewCI(client *gh.Client, signedURLClient *http.Client, shared service.CIState, opts ...expect.Option) *CI {
	c := &CI{Repository: NewRepository(client, shared), signedURLClient: signedURLClient}
	c.RunTracker = lifecycle.NewRunTrackerWithFinder[int64, runQuery](providerName, runFinder{c}, shared)
	c.Expectations = expect.New[int64](providerName, c.RunTracker, runSource{c}, shared, append([]expect.Option{
		expect.WithoutStages(errNoStages),
		expect.WithoutTriggerVariables(errNoApprovalVariables),
	}, opts...)...)
	return c
}
