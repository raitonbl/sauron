package argo

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

// Artifacts are checked by name: the workflow's are its global outputs, a step's its
// output artifacts. Both need an artifact repository configured on Argo.

// WorkflowShouldHaveAnArtifact implements `Then the workflow should have an artifact
// "{string}"`, once the workflow has finished.
func (e *Engine) WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error {
	return e.AwaitArtifacts(ctx, []string{artifact}, e.workflowArtifacts)
}

// WorkflowShouldHaveTheArtifacts implements `Then the workflow should have the
// artifacts {table}` and its table with an artifact column.
func (e *Engine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error {
	return e.AwaitArtifacts(ctx, artifacts, e.workflowArtifacts)
}

// JobShouldHaveAnArtifact implements `Then job "{string}" should have an artifact
// "{string}"`, once the step has finished.
func (e *Engine) JobShouldHaveAnArtifact(ctx context.Context, job, artifact string) error {
	return e.jobShouldHaveArtifacts(ctx, job, []string{artifact})
}

// JobShouldHaveTheArtifacts implements `Then job "{string}" should have the artifacts {table}`
// and its table with an artifact column.
func (e *Engine) JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts []string) error {
	return e.jobShouldHaveArtifacts(ctx, job, artifacts)
}

func (e *Engine) jobShouldHaveArtifacts(ctx context.Context, job string, names []string) error {
	return e.AwaitJobs(ctx, job, func(name string, jobs []expect.Job) (string, bool, error) {
		if pending, done, err := expect.AllFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		wf, err := e.client.Workflow(ctx, name)
		if err != nil {
			return "", false, err //nolint:wrapcheck // the client's own error, already prefixed
		}
		var missing []error
		for _, j := range jobs {
			have := artifactNames(wf.Status.Nodes[j.Key].Outputs)
			for _, n := range names {
				if !slices.Contains(have, n) {
					missing = append(missing, fmt.Errorf("%w: job %s has no artifact %q", expect.ErrNotMet, j.Name, n))
				}
			}
		}
		return "", true, errors.Join(missing...)
	})
}

// workflowArtifacts lists the names of the workflow's output artifacts.
func (e *Engine) workflowArtifacts(ctx context.Context, name string) ([]string, error) {
	wf, err := e.client.Workflow(ctx, name)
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

// errDownloadArtifacts is returned by every artifact download: Argo artifacts are not supported.
var errDownloadArtifacts = fmt.Errorf("%w: downloading artifacts", ErrUnsupported)

func (*Engine) WorkflowArtifact(context.Context, string) (service.Artifact, error) {
	return service.Artifact{}, errDownloadArtifacts
}

func (*Engine) JobArtifact(context.Context, string, string) ([]service.Artifact, error) {
	return nil, errDownloadArtifacts
}

func (*Engine) JobArtifacts(context.Context, string) ([]service.Artifact, error) {
	return nil, errDownloadArtifacts
}
