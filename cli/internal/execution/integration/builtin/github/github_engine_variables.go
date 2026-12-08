package github

import (
	"context"
	"fmt"

	gh "github.com/google/go-github/v93/github"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

// A repository's Actions variables, read as vars.<name>; never its secrets. Every one is plain.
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

func (h variableHost) Variables(ctx context.Context) (map[string]lifecycle.ExistingVariable, error) {
	// 30 is the most GitHub lists per page of variables.
	all, err := collect(h.e.client.Actions.ListRepoVariablesIter(ctx, h.e.state.owner, h.e.state.name, &gh.ListOptions{PerPage: 30}))
	if err != nil {
		return nil, fmt.Errorf(providerName+": repository variables: %w", err)
	}
	byName := make(map[string]lifecycle.ExistingVariable, len(all))
	for _, v := range all {
		byName[v.Name] = lifecycle.ExistingVariable{Value: v.Value}
	}
	return byName, nil
}

func (h variableHost) CreateVariable(ctx context.Context, v service.Variable) error {
	owner, name := h.e.state.owner, h.e.state.name
	if _, err := h.e.client.Actions.CreateRepoVariable(ctx, owner, name, gh.ActionsCreateVariableRequest{Name: v.Name, Value: v.Value}); err != nil {
		return fmt.Errorf(providerName+": create repository variable %q: %w", v.Name, err)
	}
	h.e.state.undo.Push(func(ctx context.Context) error {
		if _, err := h.e.client.Actions.DeleteRepoVariable(ctx, owner, name, v.Name); err != nil {
			return fmt.Errorf(providerName+": delete repository variable %q: %w", v.Name, err)
		}
		return nil
	})
	return nil
}

func (h variableHost) UpdateVariable(ctx context.Context, v service.Variable, was lifecycle.ExistingVariable) error {
	owner, name := h.e.state.owner, h.e.state.name
	if _, err := h.e.client.Actions.UpdateRepoVariable(ctx, owner, name, v.Name, gh.ActionsUpdateVariableRequest{Value: new(v.Value)}); err != nil {
		return fmt.Errorf(providerName+": update repository variable %q: %w", v.Name, err)
	}
	h.e.state.undo.Push(func(ctx context.Context) error {
		if _, err := h.e.client.Actions.UpdateRepoVariable(ctx, owner, name, v.Name, gh.ActionsUpdateVariableRequest{Value: new(was.Value)}); err != nil {
			return fmt.Errorf(providerName+": restore repository variable %q: %w", v.Name, err)
		}
		return nil
	})
	return nil
}
