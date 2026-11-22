// Package gitlab is the built-in GitLab provider: a Repository on a GitLab project
// and CI, the GitLab CI of `$ref: repository`.
package gitlab

import (
	"errors"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/kit/expect"
	"github.com/delfimarime/hecate/cli/pkg/kit/runs"
	"github.com/delfimarime/hecate/cli/pkg/kit/worktree"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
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
	shared plugin.RepositoryState
	state  *State
}

// CI embeds the scenario's *Repository, so the CI and the repository share the
// worktree, the client and the provider's state.
type CI struct {
	*Repository
	runs.Core[int64, trigger]
}

func NewRepository(client *gl.Client, shared plugin.RepositoryState) *Repository {
	r := &Repository{client: client, shared: shared, state: &State{}}
	r.Worktree = worktree.New(host{r}, shared, worktree.Config{Prefix: "gitlab"})
	return r
}

func NewCI(client *gl.Client, shared plugin.CIState) *CI {
	c := &CI{Repository: NewRepository(client, shared)}
	c.Core = runs.NewCore(
		expect.New("gitlab", source{c}),
		runs.New[int64, trigger](finder{c}, shared, runs.Config{Prefix: "gitlab"}),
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
