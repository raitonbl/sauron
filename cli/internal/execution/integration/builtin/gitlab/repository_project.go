package gitlab

import (
	"context"
	"fmt"

	gl "gitlab.com/gitlab-org/api/client-go"
)

func (r *Repository) Project(ctx context.Context, project string) (context.Context, error) {
	p, _, err := r.client.Projects.GetProject(project, nil, gl.WithContext(ctx))
	if err != nil {
		return ctx, fmt.Errorf(providerName+": project %q: %w", project, err)
	}
	r.state.project = p
	return ctx, nil
}
