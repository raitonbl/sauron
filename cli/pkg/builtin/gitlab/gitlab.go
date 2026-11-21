// Package gitlab is the built-in GitLab provider: a Repository on a GitLab project
// and, configured with `$ref: repository`, GitLab CI as its GitEngine. Both reach
// GitLab through one client and share a scenario's state.
package gitlab

import (
	"errors"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/runs"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/worktree"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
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

// Repository drives a GitLab project: it implements workflow.Repository. Every
// sentence but Project comes from worktree.Worktree, which reaches GitLab through
// host and records the Git ref of what it did in the scenario's workflow.State, where
// any engine reads it.
//
// A sentence that returns a context returns the one it was given, since godog refuses
// a nil one.
type Repository struct {
	*worktree.Worktree

	client *gl.Client
	shared workflow.State
	state  *State
}

// Engine drives GitLab CI: it implements workflow.GitEngine, and its negated forms
// (Not, NotGit) implement workflow.NegatedEngine and workflow.NegatedGitEngine. The
// workflow and job expectations come from expect.Expectations, reading GitLab through
// source.
type Engine struct {
	expect.Expectations
	runs.Tracker[int64, trigger]

	isDenyStatementDefined bool
	client                 *gl.Client
	shared                 workflow.State
	state                  *State
	// tree is the repository's worktree: a workflow cannot start on a branch it has
	// not created yet.
	tree *worktree.Worktree
}

// NewRepository returns a Repository that reaches GitLab through client and records
// Git refs in shared. A scenario gets a new value, so scenarios never share state.
func NewRepository(client *gl.Client, shared workflow.State) *Repository {
	r := &Repository{client: client, shared: shared, state: &State{}}
	r.Worktree = worktree.New(host{r}, shared, worktree.Config{Prefix: "gitlab", Unsupported: ErrUnsupported})
	return r
}

// Engine returns GitLab CI on the repository's project: the engine of
// `$ref: repository`. It shares the client and the scenario's state.
func (r *Repository) Engine() *Engine {
	e := &Engine{client: r.client, shared: r.shared, state: r.state, tree: r.Worktree}
	e.Expectations = expect.New("gitlab", source{e})
	e.Tracker = runs.New[int64, trigger](finder{e}, r.shared, runs.Config{Prefix: "gitlab"})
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
	if e.isDenyStatementDefined {
		return e
	}
	n := *e
	n.isDenyStatementDefined = true
	n.Expectations = e.Expectations.Negated()
	n.Tracker = e.Tracker.Negated()
	return &n
}
