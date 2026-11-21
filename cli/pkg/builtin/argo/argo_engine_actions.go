package argo

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrRefParameter is returned when the parameters set the one that receives the Git
	// ref.
	ErrRefParameter = errors.New("argo: the parameters set the refParameter, which receives the Git ref")
)

// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
// it submits the workflow template with the branch the repository recorded in its
// refParameter, and the parameters as its parameters.
func (e *Engine) WorkflowIsStartedOnBranch(ctx context.Context, params *godog.Table) (context.Context, error) {
	branch, err := e.StartBranch(nil, "") // Argo knows no repository, so no default branch
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	return ctx, e.submit(ctx, branch, params)
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`:
// the same, with the commit's SHA, so the workflow runs on exactly that commit.
func (e *Engine) WorkflowIsStartedOnCommit(ctx context.Context, params *godog.Table) (context.Context, error) {
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	return ctx, e.submit(ctx, ref.SHA, params)
}

// submit submits the workflow template the scenario uses, with ref in the
// refParameter, and makes the workflow the one the expectations refer to.
func (e *Engine) submit(ctx context.Context, ref string, params *godog.Table) error {
	ps, err := readParameters(params)
	if err != nil {
		return err
	}
	parameters := []string{e.refParameter + "=" + ref}
	for _, p := range ps {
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
		return err //nolint:wrapcheck // the client's own error, already prefixed
	}
	return e.Started(wf.Metadata.Name, tmpl)
}

// template returns the one workflow template the scenario uses: the one `using
// workflow` names, or the only one there is.
func (e *Engine) template(ctx context.Context) (string, error) {
	names, err := e.client.Templates(ctx)
	if err != nil {
		return "", err //nolint:wrapcheck // the client's own error, already prefixed
	}
	i, err := e.One(names)
	if err != nil {
		return "", err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	return names[i], nil
}

// readParameters reads a `with parameters:` table; nil when there is none.
func readParameters(params *godog.Table) ([]workflow.Parameter, error) {
	ps, err := workflow.ReadParameters(params)
	if err != nil {
		return nil, fmt.Errorf("argo: %w", err)
	}
	return ps, nil
}
