package gitlab

import (
	"context"
	"fmt"

	gl "gitlab.com/gitlab-org/api/client-go"
)

// Project implements `Given the project {{.project}}`. It reads the project, by path
// or ID, and keeps it for the rest of the scenario.
func (r *Repository) Project(ctx context.Context, project string) (context.Context, error) {
	p, _, err := r.client.Projects.GetProject(project, nil, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf("gitlab: project %q: %w", project, err)
	}
	r.state.project = p
	return ctx, nil
}
