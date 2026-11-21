package github

import (
	"slices"

	gh "github.com/google/go-github/v93/github"
)

// State is what the GitHub repository and engine of one scenario keep beyond the
// shared workflow.State: the GitHub objects they read and created.
type State struct {
	resources []Resource
	// owner and name are the repository the Project sentence named; project is nil
	// until it runs.
	owner, name string
	project     *gh.Repository
}

// withResource notes an object the scenario created.
func (s *State) withResource(r Resource) {
	s.resources = append(s.resources, r)
}

// Resources returns every object the scenario created, in the order it created them.
func (s *State) Resources() []Resource {
	return slices.Clone(s.resources)
}

// Kind is the kind of object a scenario creates on GitHub.
type Kind string

const (
	KindCommit      Kind = "commit"
	KindBranch      Kind = "branch"
	KindWorkflowRun Kind = "workflow_run"
	KindPullRequest Kind = "pull_request"
)

// Resource is an object a scenario created on GitHub, in the repository owner/name.
type Resource struct {
	Kind  Kind
	Owner string
	Name  string
	Ref   string
	ID    int64
}

// Removable reports whether cleanup removes the resource.
func (r Resource) Removable() bool {
	return r.Kind != KindCommit
}
