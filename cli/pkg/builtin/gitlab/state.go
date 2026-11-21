package gitlab

import (
	"slices"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// State is what the GitLab repository and engine of one scenario keep beyond the
// shared workflow.State: the GitLab objects they read and created.
type State struct {
	resources []Resource
	// project is the project the Project sentence named; nil until it runs.
	project *gl.Project
	// pipeline is the ID of the workflow the expectations refer to: the one caused by
	// the last action that created one. Zero until such an action runs, or while the
	// workflow trigger names has not been found yet.
	pipeline int64
	// trigger says how to find the workflow the last Git action caused, since a push or
	// a merge request does not return it. Nil when the action returned it.
	trigger *trigger
	// workflowName is the pattern `using workflow` names: only pipelines whose name
	// matches it are the workflow. Empty when the scenario names none.
	workflowName string
	// pipelineIID is the IID of pipeline, read once a jobs table checks how jobs start.
	pipelineIID int64
	// seen is the last Git ref the engine followed, or the one an action that created
	// a workflow spent.
	seen workflow.GitRef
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
