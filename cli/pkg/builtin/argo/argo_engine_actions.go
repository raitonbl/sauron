package argo

import (
	"context"
	"errors"
	"fmt"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

var (
	// ErrNoBranch is returned when a workflow is started on the branch before the
	// repository recorded one: Argo has no default branch.
	ErrNoBranch = errors.New("argo: no branch: the context names none, or the new branch is not created yet")
	// ErrNoCommit is returned when a workflow is started on the commit before the
	// scenario made one.
	ErrNoCommit = errors.New("argo: no commit: the scenario has not pushed one")
	// ErrNoTemplate is returned when no workflow template is the one the scenario uses.
	ErrNoTemplate = errors.New("argo: no workflow template is the workflow")
	// ErrAmbiguousTemplate is returned when more than one workflow template could be
	// the one the scenario uses.
	ErrAmbiguousTemplate = errors.New("argo: more than one workflow template could be the workflow: name it with `using workflow`")
	// ErrRefParameter is returned when the parameters set the one that receives the Git
	// ref.
	ErrRefParameter = errors.New("argo: the parameters set the refParameter, which receives the Git ref")
)

// WorkflowIsStartedOnBranch implements `When the workflow is started on the branch`:
// it submits the workflow template with the branch the repository recorded in its
// refParameter, and the parameters as its parameters.
func (e *Engine) WorkflowIsStartedOnBranch(ctx context.Context, params *godog.Table) (context.Context, error) {
	ref, err := e.GitRef()
	if err != nil {
		return ctx, err
	}
	if ref.Branch == "" {
		return ctx, ErrNoBranch
	}
	return ctx, e.submit(ctx, ref.Branch, params)
}

// WorkflowIsStartedOnCommit implements `When the workflow is started on the commit`:
// the same, with the commit's SHA, so the workflow runs on exactly that commit.
func (e *Engine) WorkflowIsStartedOnCommit(ctx context.Context, params *godog.Table) (context.Context, error) {
	ref, err := e.GitRef()
	if err != nil {
		return ctx, err
	}
	if ref.SHA == "" {
		return ctx, ErrNoCommit
	}
	return ctx, e.submit(ctx, ref.SHA, params)
}

// UserTriggersJob implements `When the user triggers job {{.job}}`: once the suspend
// step waits, it supplies the parameters as the step's output parameters, then resumes
// it. Every step the job names is resumed.
func (e *Engine) UserTriggersJob(ctx context.Context, job string, params *godog.Table) (context.Context, error) {
	ps, err := readParameters(params)
	if err != nil {
		return ctx, err
	}
	outputs := make(map[string]string, len(ps))
	for _, p := range ps {
		outputs[p.Name] = p.Value
	}
	name, _ := e.Known()
	var waiting []expect.Job
	err = e.AwaitJobs(ctx, job, func(jobs []expect.Job) (string, bool, error) {
		waiting = jobs
		return expect.AllReached(jobs, workflow.StatusWaiting)
	})
	if err != nil {
		return ctx, err
	}
	for _, j := range waiting {
		if len(outputs) > 0 {
			if err := e.client.SetOutputs(ctx, name, j.Key, outputs); err != nil {
				return ctx, err //nolint:wrapcheck // the client's own error, already prefixed
			}
		}
		if err := e.client.Resume(ctx, name, j.Key); err != nil {
			return ctx, err //nolint:wrapcheck // the client's own error, already prefixed
		}
	}
	return ctx, nil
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
	var found []string
	for _, n := range names {
		if e.Selects(n) {
			found = append(found, n)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("%w: %q", ErrNoTemplate, e.WorkflowName())
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("%w: %q", ErrAmbiguousTemplate, found)
	}
}

// readParameters reads a `with parameters:` table; nil when there is none.
func readParameters(params *godog.Table) ([]workflow.Parameter, error) {
	ps, err := workflow.ReadParameters(params)
	if err != nil {
		return nil, fmt.Errorf("argo: %w", err)
	}
	return ps, nil
}
