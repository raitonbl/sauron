package gitlab

import (
	"context"
	"fmt"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

// The one scope Sauron writes and accepts: every environment.
const allEnvironments = "*"

type variableHost struct {
	e *CI
}

func (e *CI) ProjectHasVariables(ctx context.Context, variables []service.Variable) (context.Context, error) {
	return ctx, lifecycle.PutVariables(ctx, providerName, variableHost{e}, variables)
}

func (h variableHost) RequireProject() error {
	_, err := h.e.state.requireProject()
	return err
}

// A key GitLab holds under another scope than every environment, or under several, is not plain:
// Sauron never touches a variable's scoping.
func (h variableHost) Variables(ctx context.Context) (map[string]lifecycle.ExistingVariable, error) {
	opts := &gl.ListProjectVariablesOptions{ListOptions: gl.ListOptions{PerPage: 100}}
	all, err := gl.ScanAndCollect(func(p gl.PaginationOptionFunc) ([]*gl.ProjectVariable, *gl.Response, error) {
		return h.e.client.ProjectVariables.ListVariables(h.e.state.project.ID, opts, gl.WithContext(ctx), p)
	})
	if err != nil {
		return nil, fmt.Errorf(providerName+": project variables: %w", err)
	}
	byKey := make(map[string]lifecycle.ExistingVariable, len(all))
	for _, v := range all {
		if _, twice := byKey[v.Key]; twice || v.EnvironmentScope != allEnvironments {
			byKey[v.Key] = lifecycle.ExistingVariable{NotPlain: "scoped to an environment"}
			continue
		}
		byKey[v.Key] = existingVariable(v)
	}
	return byKey, nil
}

func (h variableHost) CreateVariable(ctx context.Context, v service.Variable) error {
	project := h.e.state.project.ID
	opts := &gl.CreateProjectVariableOptions{
		Key:              new(v.Name),
		Value:            new(v.Value),
		VariableType:     new(gl.EnvVariableType),
		EnvironmentScope: new(allEnvironments),
		Protected:        new(false),
		Masked:           new(false),
	}
	if _, _, err := h.e.client.ProjectVariables.CreateVariable(project, opts, gl.WithContext(ctx)); err != nil {
		return fmt.Errorf(providerName+": create project variable %q: %w", v.Name, err)
	}
	h.e.state.undo.Push(func(ctx context.Context) error {
		opts := &gl.RemoveProjectVariableOptions{Filter: &gl.VariableFilter{EnvironmentScope: allEnvironments}}
		if _, err := h.e.client.ProjectVariables.RemoveVariable(project, v.Name, opts, gl.WithContext(ctx)); err != nil {
			return fmt.Errorf(providerName+": delete project variable %q: %w", v.Name, err)
		}
		return nil
	})
	return nil
}

// Unprotected, so the pipeline of an unprotected branch, a scenario's new branch, reads it.
func (h variableHost) UpdateVariable(ctx context.Context, v service.Variable, was lifecycle.ExistingVariable) error {
	project := h.e.state.project.ID
	if err := h.update(ctx, project, v.Name, v.Value, false); err != nil {
		return fmt.Errorf(providerName+": update project variable %q: %w", v.Name, err)
	}
	h.e.state.undo.Push(func(ctx context.Context) error {
		if err := h.update(ctx, project, v.Name, was.Value, was.Protected); err != nil {
			return fmt.Errorf(providerName+": restore project variable %q: %w", v.Name, err)
		}
		return nil
	})
	return nil
}

func (h variableHost) update(ctx context.Context, project int64, key, value string, protected bool) error {
	opts := &gl.UpdateProjectVariableOptions{
		Value:     new(value),
		Protected: new(protected),
		Filter:    &gl.VariableFilter{EnvironmentScope: allEnvironments},
	}
	_, _, err := h.e.client.ProjectVariables.UpdateVariable(project, key, opts, gl.WithContext(ctx))
	return err //nolint:wrapcheck // wrapped by the caller
}

func existingVariable(v *gl.ProjectVariable) lifecycle.ExistingVariable {
	was := lifecycle.ExistingVariable{Value: v.Value, Protected: v.Protected}
	switch {
	case v.Hidden:
		was.NotPlain = "hidden"
	case v.Masked:
		was.NotPlain = "masked"
	case v.VariableType == gl.FileVariableType:
		was.NotPlain = "a file variable"
	}
	return was
}
