package gitlab

import (
	"slices"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin"
)

type State struct {
	plugin.State
	resources []Resource
	commits   []*gl.CommitActionOptions
}

// withCommit adds a file change to the next commit.
func (s *State) withCommit(action *gl.CommitActionOptions) {
	s.commits = append(s.commits, action)
}

// withResource notes an object the scenario created.
func (s *State) withResource(r Resource) {
	s.resources = append(s.resources, r)
}

// Commits returns the file changes of the next commit, in the order they were staged.
func (s *State) Commits() []*gl.CommitActionOptions {
	return slices.Clone(s.commits)
}

// Clear forgets the staged changes, once a commit has sent them.
func (s *State) Clear() {
	s.commits = nil
}

// Resources returns every object the scenario created, in the order it created them.
func (s *State) Resources() []Resource {
	return slices.Clone(s.resources)
}

// Kind is the kind of object a scenario creates on GitLab.
type Kind string

const (
	KindCommit       Kind = "commit"
	KindBranch       Kind = "branch"
	KindPipeline     Kind = "pipeline"
	KindMergeRequest Kind = "merge_request"
)

// Resource is an object a scenario created on GitLab.
type Resource struct {
	Kind    Kind
	Project int64
	Ref     string
	ID      int64
}

// Removable reports whether cleanup removes the resource.
func (r Resource) Removable() bool {
	return r.Kind != KindCommit
}
