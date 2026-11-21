package github

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidProject is returned for a project that is not owner/name.
var ErrInvalidProject = errors.New("github: the project is owner/name")

// Project implements `Given the project {{.project}}`: the repository owner/name,
// read once and kept for the rest of the scenario.
func (r *Repository) Project(ctx context.Context, project string) (context.Context, error) {
	owner, name, ok := strings.Cut(project, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return ctx, fmt.Errorf("%w: %q", ErrInvalidProject, project)
	}
	p, _, err := r.client.Repositories.Get(ctx, owner, name)
	if err != nil {
		return ctx, fmt.Errorf("github: project %q: %w", project, err)
	}
	r.state.owner, r.state.name, r.state.project = owner, name, p
	return ctx, nil
}
