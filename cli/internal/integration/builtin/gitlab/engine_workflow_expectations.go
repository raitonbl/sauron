package gitlab

import (
	"context"
	"fmt"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// {{.artifact}}`. GitLab stores artifacts on jobs, so it is an error.
func (*CI) WorkflowShouldHaveAnArtifact(context.Context, string) error {
	return errWorkflowArtifacts
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts:`. GitLab stores artifacts on jobs, so it is an error.
func (*CI) WorkflowShouldHaveTheArtifacts(context.Context, notation.Table) error {
	return errWorkflowArtifacts
}

var errWorkflowArtifacts = fmt.Errorf("%w: artifacts belong to jobs on GitLab: check them with `job … should have an artifact …`", ErrUnsupported)
