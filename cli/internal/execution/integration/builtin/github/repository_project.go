package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var errInvalidProject = errors.New(providerName + ": the project is owner/name")

// The repository owner/name is read once and kept for the rest of the scenario.
func (r *Repository) Project(ctx context.Context, project string) (context.Context, error) {
	owner, name, ok := strings.Cut(project, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return ctx, fmt.Errorf("%w: %q", errInvalidProject, project)
	}
	p, _, err := r.client.Repositories.Get(ctx, owner, name)
	if err != nil {
		return ctx, fmt.Errorf(providerName+": project %q: %w", project, err)
	}
	r.state.owner, r.state.name, r.state.project = owner, name, p
	return ctx, nil
}
