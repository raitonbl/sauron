package gitlab

import (
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// GitlabAPI drives GitLab: it implements workflow.GitAPI and workflow.WorkflowAPI, and
// its negated form (Not) implements workflow.NegatedWorkflowAPI.
//
// A sentence that returns a context returns the one it was given, since godog refuses
// a nil one.
type GitlabAPI struct {
	isDenyStatementDefined bool
	state                  *State
	client                 *gl.Client
}

// New returns a GitlabAPI that reaches GitLab through client, with an empty State.
// A scenario gets a new value, so scenarios never share state.
func New(client *gl.Client) *GitlabAPI {
	return &GitlabAPI{client: client, state: &State{}}
}

// Not returns the negated form of the expectations that have one: a GitlabAPI with the
// negated flag set, sharing the client and the state, so a negated expectation reads
// the same workflow as the positive ones. A value that is already negated is returned
// as it is.
func (a *GitlabAPI) Not() workflow.NegatedWorkflowAPI {
	if a.isDenyStatementDefined {
		return a
	}
	return &GitlabAPI{client: a.client, state: a.state, isDenyStatementDefined: true}
}
