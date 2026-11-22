package argo

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

var (
	// ErrRefParameter is returned when the parameters set the one that receives the Git
	// ref.
	ErrRefParameter = errors.New("argo: the parameters set the refParameter, which receives the Git ref")
)

// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
// it submits the workflow template with the branch the repository recorded in its
// refParameter, and the parameters as its parameters.
func (e *Engine) WorkflowIsStartedOnBranch(ctx context.Context) (context.Context, error) {
	return e.startOnBranch(ctx, nil)
}

// WorkflowIsStartedOnBranchWithVariables implements `When the workflow is started on
// the branch with the variables:`: the same, with the variables of its table.
func (e *Engine) WorkflowIsStartedOnBranchWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	return e.startOnBranch(ctx, variables)
}

// startOnBranch starts the workflow on the branch, with variables; nil for none.
func (e *Engine) startOnBranch(ctx context.Context, variables *godog.Table) (context.Context, error) {
	branch, err := e.StartBranch(nil, "") // Argo knows no repository, so no default branch
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	return ctx, e.submit(ctx, branch, variables)
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`:
// the same, with the commit's SHA, so the workflow runs on exactly that commit.
func (e *Engine) WorkflowIsStartedOnCommit(ctx context.Context) (context.Context, error) {
	return e.startOnCommit(ctx, nil)
}

// WorkflowIsStartedOnCommitWithVariables implements `When the workflow is started on
// the commit with the variables:`: the same, with the variables of its table.
func (e *Engine) WorkflowIsStartedOnCommitWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	return e.startOnCommit(ctx, variables)
}

// startOnCommit starts the workflow on the commit, with variables; nil for none.
func (e *Engine) startOnCommit(ctx context.Context, variables *godog.Table) (context.Context, error) {
	ref, err := e.StartCommit()
	if err != nil {
		return ctx, err //nolint:wrapcheck // the tracker's own error, already prefixed
	}
	return ctx, e.submit(ctx, ref.SHA, variables)
}

// submit submits the workflow template the scenario uses, with ref in the
// refParameter, and makes the workflow the one the expectations refer to.
func (e *Engine) submit(ctx context.Context, ref string, variables *godog.Table) error {
	ps, err := readVariables(variables)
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
	return e.Started(wf.Metadata.Name, tmpl, e.workflows+wf.Metadata.Name)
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

// readVariables reads a `with the variables:` table; nil when there is none.
func readVariables(variables *godog.Table) ([]workflow.Variable, error) {
	ps, err := workflow.ReadVariables(variables)
	if err != nil {
		return nil, fmt.Errorf("argo: %w", err)
	}
	return ps, nil
}
