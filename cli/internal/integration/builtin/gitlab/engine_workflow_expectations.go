package gitlab

import (
	"context"
	"fmt"
)

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// "{string}"`. GitLab stores artifacts on jobs, so it is an error.
func (*CI) WorkflowShouldHaveAnArtifact(context.Context, string) error {
	return errWorkflowArtifacts
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts {table}`. GitLab stores artifacts on jobs, so it is an error.
func (*CI) WorkflowShouldHaveTheArtifacts(context.Context, []string) error {
	return errWorkflowArtifacts
}

var errWorkflowArtifacts = fmt.Errorf("%w: artifacts belong to jobs on GitLab: check them with `job … should have an artifact …`", ErrUnsupported)
