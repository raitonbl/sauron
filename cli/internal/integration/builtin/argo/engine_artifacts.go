package argo

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// Artifacts are checked by name: the workflow's are its global outputs, a step's its
// output artifacts. Both need an artifact repository configured on Argo.

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// {{.artifact}}`, once the workflow has finished.
func (e *Engine) WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error {
	return e.AwaitArtifacts(ctx, []string{artifact}, e.workflowArtifacts)
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts:` and its table with an artifact column.
func (e *Engine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts notation.Table) error {
	names, err := e.ArtifactNames(artifacts)
	if err != nil {
		return err //nolint:wrapcheck // already prefixed
	}
	return e.AwaitArtifacts(ctx, names, e.workflowArtifacts)
}

// JobShouldHaveAnArtifact implements `Then job {{.job}} should have an artifact
// {{.artifact}}`, once the step has finished.
func (e *Engine) JobShouldHaveAnArtifact(ctx context.Context, job, artifact string) error {
	return e.jobShouldHaveArtifacts(ctx, job, []string{artifact})
}

// JobShouldHaveTheArtifacts implements `Then job {{.job}} should have the artifacts:`
// and its table with an artifact column.
func (e *Engine) JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts notation.Table) error {
	names, err := e.ArtifactNames(artifacts)
	if err != nil {
		return err //nolint:wrapcheck // already prefixed
	}
	return e.jobShouldHaveArtifacts(ctx, job, names)
}

func (e *Engine) jobShouldHaveArtifacts(ctx context.Context, job string, names []string) error {
	return e.AwaitJobs(ctx, job, func(jobs []expect.Job) (string, bool, error) {
		if pending, done, err := expect.AllFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		wf, err := e.workflow(ctx)
		if err != nil {
			return "", false, err //nolint:wrapcheck // the client's own error, already prefixed
		}
		var missing []error
		for _, j := range jobs {
			have := artifactNames(wf.Status.Nodes[j.Key].Outputs)
			for _, n := range names {
				if !slices.Contains(have, n) {
					missing = append(missing, fmt.Errorf("%w: job %s has no artifact %q", ErrNotMet, j.Name, n))
				}
			}
		}
		return "", true, errors.Join(missing...)
	})
}

// workflowArtifacts lists the names of the workflow's output artifacts.
func (e *Engine) workflowArtifacts(ctx context.Context) ([]string, error) {
	wf, err := e.workflow(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // the client's own error, already prefixed
	}
	return artifactNames(wf.Status.Outputs), nil
}

// artifactNames returns the names of the artifacts in o.
func artifactNames(o *Outputs) []string {
	if o == nil {
		return nil
	}
	names := make([]string, 0, len(o.Artifacts))
	for _, a := range o.Artifacts {
		names = append(names, a.Name)
	}
	return names
}
