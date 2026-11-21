package gitlab

import (
	"context"
	"errors"
	"fmt"

	gl "gitlab.com/gitlab-org/api/client-go"
)

var (
	// ErrNoProject is returned by a sentence that needs the project before the
	// scenario named it.
	ErrNoProject = errors.New("gitlab: no project: the scenario needs `Given the project … on service …` first")
	// ErrNoWorkflow is returned by an expectation that runs before any action created
	// a workflow, or could find one.
	ErrNoWorkflow = errors.New("gitlab: no workflow: no action has created one yet")
)

// Project implements `Given the project {{.project}} on service {{.service}}`. It
// reads the project, by path or ID, and keeps it for the rest of the scenario. The
// service only routes the scenario to this adapter; the adapter does not read it.
func (a *GitlabAPI) Project(ctx context.Context, project, _ string) (context.Context, error) {
	p, _, err := a.client.Projects.GetProject(project, nil, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: project %q: %w", project, err)
	}
	a.state.project = p
	return ctx, nil
}
