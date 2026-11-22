// Package github is the built-in GitHub provider: a Repository on a GitHub repository
// and CI, the GitHub Actions of `$ref: repository`.
package github

import (
	"errors"
	"fmt"
	"net/http"

	gh "github.com/google/go-github/v93/github"

	"github.com/delfimarime/hecate/cli/pkg/kit/expect"
	"github.com/delfimarime/hecate/cli/pkg/kit/runs"
	"github.com/delfimarime/hecate/cli/pkg/kit/worktree"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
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
	shared plugin.RepositoryState
	state  *State
}

// CI embeds the scenario's *Repository, so the CI and the repository share the
// worktree, the client and the provider's state.
type CI struct {
	*Repository
	runs.Core[int64, trigger]
}

func NewRepository(client *gh.Client, shared plugin.RepositoryState) *Repository {
	r := &Repository{client: client, shared: shared, state: &State{}}
	r.Worktree = worktree.New(host{r}, shared, worktree.Config{Prefix: "github"})
	return r
}

func NewCI(client *gh.Client, shared plugin.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.Core = runs.NewCore(
		expect.New("github", source{c},
			expect.WithoutStages(errStages),
			expect.WithoutTriggerVariables(errApprovalVariables),
		),
		runs.New[int64, trigger](finder{c}, shared, runs.Config{Prefix: "github"}),
	)
	return c
}

// Not returns the negated form of the expectations that have one.
func (e *CI) Not() workflow.NegatedEngine {
	return e.negated()
}

// NotGit returns the negated form of the expectations a GitEngine adds.
func (e *CI) NotGit() workflow.NegatedGitEngine {
	return e.negated()
}

// negated copies only Core: the copy keeps the same *Repository.
func (e *CI) negated() *CI {
	if e.IsNegated() {
		return e
	}
	n := *e
	n.Core = e.Negated() // Core.Negated: the expectations and the tracker
	return &n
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
