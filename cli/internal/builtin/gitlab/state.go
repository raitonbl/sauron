package gitlab

import (
	"slices"

	gl "gitlab.com/gitlab-org/api/client-go"
)

// State is what the GitLab repository and engine of one scenario keep beyond the
// shared workflow.State: the GitLab objects they read and created.
type State struct {
	resources []Resource
	// project is the project the Project sentence named; nil until it runs.
	project *gl.Project
	// iid is the IID of a pipeline, read once a jobs table checks how its jobs start.
	iid struct{ pipeline, iid int64 }
}

// withResource notes an object the scenario created.
func (s *State) withResource(r Resource) {
	s.resources = append(s.resources, r)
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
