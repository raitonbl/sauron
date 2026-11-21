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
	// project is the project the Project sentence named; nil until it runs.
	project *gl.Project
	// pipeline is the ID of the workflow the expectations refer to: the one caused by
	// the last action that created one. Zero until such an action runs, or while the
	// workflow trigger names has not been found yet.
	pipeline int64
	// trigger says how to find the workflow the last Git action caused, since a push or
	// a merge request does not return it. Nil when the action returned it.
	trigger *trigger
	// mergeRequest is "the merge request": the one the context named or the scenario
	// opened. Nil until one of them runs.
	mergeRequest *gl.MergeRequest
	// workflowName is the pattern `using workflow` names: only pipelines whose name
	// matches it are the workflow. Empty when the scenario names none.
	workflowName string
	// branch is the branch the context named; nil when it named none.
	branch *workBranch
	// committed is set once the scenario made its commit: it makes at most one.
	committed bool
}

// withCommit adds a file change to the next commit, in place of an earlier change to
// the same file.
func (s *State) withCommit(action *gl.CommitActionOptions) {
	i := slices.IndexFunc(s.commits, func(c *gl.CommitActionOptions) bool { return *c.FilePath == *action.FilePath })
	if i < 0 {
		s.commits = append(s.commits, action)
		return
	}
	s.commits[i] = action
}

// staged returns a copy of the change staged for path, or nil.
func (s *State) staged(path string) *gl.CommitActionOptions {
	i := slices.IndexFunc(s.commits, func(c *gl.CommitActionOptions) bool { return *c.FilePath == path })
	if i < 0 {
		return nil
	}
	c := *s.commits[i]
	return &c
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
