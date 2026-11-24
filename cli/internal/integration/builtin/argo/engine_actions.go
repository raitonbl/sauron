package argo

import (
	"context"
	"errors"
	"fmt"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

var (
	ErrRefParameter = errors.New(providerName + ": the parameters set the refParameter, which receives the Git ref")
)

func (e *Engine) WorkflowIsStartedOnBranch(ctx context.Context, variables []service.Variable) (context.Context, error) {
	branch, err := e.StartBranch(nil, "") // Argo knows no repository, so no default branch
	if err != nil {
		return ctx, err
	}
	return ctx, e.submit(ctx, branch, variables)
}

func (e *Engine) WorkflowIsStartedOnCommit(ctx context.Context, variables []service.Variable) (context.Context, error) {
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err
	}
	return ctx, e.submit(ctx, ref.SHA, variables)
}

// It makes the workflow the one the expectations refer to.
func (e *Engine) submit(ctx context.Context, ref string, variables []service.Variable) error {
	parameters := []string{e.refParameter + "=" + ref}
	for _, p := range variables {
		if p.Name == e.refParameter {
			return fmt.Errorf("%w: %q", ErrRefParameter, e.refParameter)
		}
		parameters = append(parameters, p.Name+"="+p.Value)
	}
	tmpl, err := e.template(ctx)
	if err != nil {
		return err
	}
	wf, err := e.client.Submit(ctx, tmpl, parameters)
	if err != nil {
		return err
	}
	return e.Started(wf.Metadata.Name, tmpl, e.workflows+wf.Metadata.Name)
}

// template returns the one workflow template the scenario uses: the one `using
// workflow` names, or the only one there is.
func (e *Engine) template(ctx context.Context) (string, error) {
	names, err := e.client.Templates(ctx)
	if err != nil {
		return "", err
	}
	i, err := e.One(names)
	if err != nil {
		return "", err
	}
	return names[i], nil
}
