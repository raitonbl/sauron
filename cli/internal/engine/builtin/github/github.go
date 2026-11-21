// Package github is the built-in GitHub provider: a Repository on a GitHub repository
// and, configured with `$ref: repository`, GitHub Actions as its GitEngine. Both reach
// GitHub through one client and share a scenario's state.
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

// errApprovalParameters is returned by triggering a job with parameters: a manual job
// on GitHub waits on an approval, which takes none.
var errApprovalParameters = fmt.Errorf("%w: approving a deployment takes no parameters", ErrUnsupported)

// Repository drives a GitHub repository: it implements workflow.Repository. Every
// sentence but Project comes from worktree.Worktree, which reaches GitHub through host
// and records the Git ref of what it did in the scenario's plugin.State, where any
// engine reads it. The language calls a pull request a merge request.
//
// A sentence that returns a context returns the one it was given, since godog refuses
// a nil one.
type Repository struct {
	*worktree.Worktree

	client *gh.Client
	shared plugin.State
	state  *State
}

// Engine drives GitHub Actions: it implements workflow.GitEngine, and its negated
// forms (Not, NotGit) implement workflow.NegatedEngine and workflow.NegatedGitEngine.
// The workflow and job expectations come from expect.Expectations, reading GitHub
// through source. A workflow is a workflow run.
type Engine struct {
	runs.Core[int64, trigger]

	client *gh.Client
	shared plugin.State
	state  *State
	// tree is the repository's worktree: a workflow cannot start on a branch it has
	// not created yet.
	tree *worktree.Worktree
}

// NewRepository returns a Repository that reaches GitHub through client and records
// Git refs in shared. A scenario gets a new value, so scenarios never share state.
func NewRepository(client *gh.Client, shared plugin.State) *Repository {
	r := &Repository{client: client, shared: shared, state: &State{}}
	r.Worktree = worktree.New(host{r}, shared, worktree.Config{Prefix: "github", Unsupported: ErrUnsupported})
	return r
}

// Engine returns GitHub Actions on the repository: the engine of `$ref: repository`.
// It shares the client and the scenario's state.
func (r *Repository) Engine() *Engine {
	e := &Engine{client: r.client, shared: r.shared, state: r.state, tree: r.Worktree}
	e.Core = runs.NewCore(
		expect.New("github", source{e},
			expect.WithoutStages(errStages),
			expect.WithoutTriggerParameters(errApprovalParameters),
		),
		runs.New[int64, trigger](finder{e}, r.shared, runs.Config{Prefix: "github"}),
	)
	return e
}

// Not returns the negated form of the expectations that have one.
func (e *Engine) Not() workflow.NegatedEngine {
	return e.negated()
}

// NotGit returns the negated form of the expectations a GitEngine adds.
func (e *Engine) NotGit() workflow.NegatedGitEngine {
	return e.negated()
}

// negated returns an Engine with the negated flag set, sharing the client and the
// state, so a negated expectation reads the same workflow as the positive ones. A
// value that is already negated is returned as it is.
func (e *Engine) negated() *Engine {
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
