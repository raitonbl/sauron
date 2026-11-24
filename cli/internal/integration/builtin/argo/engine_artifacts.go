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

func (e *Engine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error {
	return e.AwaitArtifacts(ctx, artifacts, e.workflowArtifacts)
}

func (e *Engine) JobShouldHaveTheArtifacts(ctx context.Context, job string, names []string) error {
	return e.AwaitFinishedJobs(ctx, job, func(name string, jobs []expect.Job) error {
		wf, err := e.client.Workflow(ctx, name)
		if err != nil {
			return err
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
		return errors.Join(missing...)
	})
}

func (e *Engine) workflowArtifacts(ctx context.Context, name string) ([]string, error) {
	wf, err := e.client.Workflow(ctx, name)
	if err != nil {
		return nil, err
	}
	return artifactNames(wf.Status.Outputs), nil
}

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
