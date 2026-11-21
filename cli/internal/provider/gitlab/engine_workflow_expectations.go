package gitlab

import (
	"context"
	"fmt"

	"github.com/cucumber/godog"
)

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// {{.artifact}}`. GitLab stores artifacts on jobs, so it is an error.
func (*Engine) WorkflowShouldHaveAnArtifact(context.Context, string) error {
	return errWorkflowArtifacts
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts:`. GitLab stores artifacts on jobs, so it is an error.
func (*Engine) WorkflowShouldHaveTheArtifacts(context.Context, *godog.Table) error {
	return errWorkflowArtifacts
}

var errWorkflowArtifacts = fmt.Errorf("%w: artifacts belong to jobs on GitLab: check them with `job … should have an artifact …`", ErrUnsupported)
