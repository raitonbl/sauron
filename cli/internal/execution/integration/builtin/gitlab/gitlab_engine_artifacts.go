package gitlab

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

var errNoWorkflowArtifacts = fmt.Errorf("%w: artifacts belong to jobs on GitLab: check them with `job … should have an artifact …`", errUnsupported)

func (*CI) WorkflowShouldHaveTheArtifacts(context.Context, []string) error {
	return errNoWorkflowArtifacts
}

// On GitLab an artifact is a file path in the job's artifacts.
func (e *CI) JobShouldHaveTheArtifacts(ctx context.Context, job string, paths []string) error {
	return e.AwaitFinishedJobs(ctx, job, func(_ int64, jobs []expect.Job) error {
		var missing []error
		for _, j := range jobs {
			for _, p := range paths {
				exists, err := e.artifactExists(ctx, j, p)
				if err != nil {
					return err
				}
				if !exists {
					missing = append(missing, &step.MismatchError{Expected: fmt.Sprintf("artifact %q", p), Actual: "no such artifact", Err: fmt.Errorf("%w: job %s has no artifact %q", expect.ErrNotMet, j.Name, p)})
				}
			}
		}
		return errors.Join(missing...)
	})
}

// Reads the artifact to its end: client-go's Do discards a body it is given nowhere to put, so memory stays constant,
// where DownloadSingleArtifactsFile buffers the whole file. A GET, since a HEAD may not survive an object-storage redirect.
func (e *CI) artifactExists(ctx context.Context, j expect.Job, p string) (bool, error) {
	req, err := e.client.NewRequest(http.MethodGet, fmt.Sprintf("projects/%d/jobs/%d/artifacts/%s", e.state.project.ID, j.ID, e.escapePath(p)), nil, []gl.RequestOptionFunc{gl.WithContext(ctx)})
	if err == nil {
		_, err = e.client.Do(req, nil)
	}
	switch {
	case errors.Is(err, gl.ErrNotFound):
		return false, nil
	case err != nil:
		return false, fmt.Errorf(providerName+": artifact %q of job %s: %w", p, j.Name, err)
	}
	return true, nil
}

func (*CI) WorkflowArtifact(context.Context, string) (service.Artifact, error) {
	return service.Artifact{}, errNoWorkflowArtifacts
}

// Waits until the jobs have finished.
func (e *CI) JobArtifact(ctx context.Context, job, file string) ([]service.Artifact, error) {
	return e.jobArtifacts(ctx, job, func(j expect.Job) service.Artifact {
		return service.Artifact{
			Key:  fmt.Sprintf(providerName+":job/%d/%s", j.ID, file),
			Name: path.Base(file),
			Fetch: func(ctx context.Context, w io.Writer) error {
				return e.stream(ctx, fmt.Sprintf("projects/%d/jobs/%d/artifacts/%s", e.state.project.ID, j.ID, e.escapePath(file)), w)
			},
		}
	})
}

// Waits until the jobs have finished.
func (e *CI) JobArtifacts(ctx context.Context, job string) ([]service.Artifact, error) {
	return e.jobArtifacts(ctx, job, func(j expect.Job) service.Artifact {
		return service.Artifact{
			Key:  fmt.Sprintf(providerName+":job/%d", j.ID),
			Name: "artifacts.zip",
			Fetch: func(ctx context.Context, w io.Writer) error {
				return e.stream(ctx, fmt.Sprintf("projects/%d/jobs/%d/artifacts", e.state.project.ID, j.ID), w)
			},
		}
	})
}

func (e *CI) jobArtifacts(ctx context.Context, job string, of func(expect.Job) service.Artifact) ([]service.Artifact, error) {
	var found []service.Artifact
	err := e.AwaitFinishedJobs(ctx, job, func(_ int64, jobs []expect.Job) error {
		found = make([]service.Artifact, len(jobs))
		for i, j := range jobs {
			found[i] = of(j)
		}
		return nil
	})
	return found, err
}

// Leaves the retries to the workspace, so http.download.max_attempts is the only bound.
func (e *CI) noRetry(context.Context, *http.Response, error) (bool, error) { return false, nil }

func (e *CI) stream(ctx context.Context, p string, w io.Writer) error {
	req, err := e.client.NewRequest(http.MethodGet, p, nil, []gl.RequestOptionFunc{gl.WithContext(ctx), gl.WithRequestRetry(e.noRetry)})
	if err != nil {
		return fmt.Errorf(providerName+": %s: %w", p, err)
	}
	resp, err := e.client.Do(req, retryableBodyWriter{w})
	if err == nil {
		return nil
	}
	err = fmt.Errorf(providerName+": %s: %w", p, err)
	if resp == nil || resp.Response == nil {
		return workspace.Retryable(err)
	}
	return workspace.ClassifyStatus(resp.StatusCode, err)
}

// Reaches the body client-go copies into it through io.Copy's call of ReadFrom, the only access
// client-go gives: a net/http body has no WriteTo to take precedence.
type retryableBodyWriter struct{ w io.Writer }

func (b retryableBodyWriter) Write(p []byte) (int, error) {
	return b.w.Write(p) //nolint:wrapcheck // the workspace's own error
}

func (b retryableBodyWriter) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(b.w, workspace.RetryableReads(r)) //nolint:wrapcheck // the workspace's own error, or a marked read
}

func (e *CI) escapePath(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return strings.Join(segments, "/")
}
