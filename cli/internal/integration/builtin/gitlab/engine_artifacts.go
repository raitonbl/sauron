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

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

var errWorkflowArtifacts = fmt.Errorf("%w: artifacts belong to jobs on GitLab: check them with `job … should have an artifact …`", errUnsupported)

func (*CI) WorkflowShouldHaveTheArtifacts(context.Context, []string) error {
	return errWorkflowArtifacts
}

// On GitLab an artifact is a file path in the job's artifacts.
func (e *CI) JobShouldHaveTheArtifacts(ctx context.Context, job string, paths []string) error {
	return e.AwaitFinishedJobs(ctx, job, func(_ int64, jobs []expect.Job) error {
		var missing []error
		for _, j := range jobs {
			for _, p := range paths {
				_, _, err := e.client.Jobs.DownloadSingleArtifactsFile(e.state.project.ID, j.ID, p, gl.WithContext(ctx))
				switch {
				case errors.Is(err, gl.ErrNotFound):
					missing = append(missing, fmt.Errorf("%w: job %s has no artifact %q", expect.ErrNotMet, j.Name, p))
				case err != nil:
					return fmt.Errorf(providerName+": artifact %q of job %s: %w", p, j.Name, err)
				}
			}
		}
		return errors.Join(missing...)
	})
}

// WorkflowArtifact is an error: GitLab stores artifacts on jobs.
func (*CI) WorkflowArtifact(context.Context, string) (service.Artifact, error) {
	return service.Artifact{}, errWorkflowArtifacts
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

// jobArtifacts describes the artifact of each job named job, once they have finished.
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

// noRetry leaves the retries to the workspace, so http.download.max_attempts is the only
// bound.
func (e *CI) noRetry(context.Context, *http.Response, error) (bool, error) { return false, nil }

func (e *CI) stream(ctx context.Context, p string, w io.Writer) error {
	req, err := e.client.NewRequest(http.MethodGet, p, nil, []gl.RequestOptionFunc{gl.WithContext(ctx), gl.WithRequestRetry(e.noRetry)})
	if err != nil {
		return fmt.Errorf(providerName+": %s: %w", p, err)
	}
	resp, err := e.client.Do(req, bodyReads{w})
	if err == nil {
		return nil
	}
	err = fmt.Errorf(providerName+": %s: %w", p, err)
	if resp == nil || resp.Response == nil {
		return workspace.Retryable(err)
	}
	return workspace.StatusError(resp.StatusCode, err)
}

// bodyReads reaches the body client-go copies into it through io.Copy's call of ReadFrom,
// the only access client-go gives: a net/http body has no WriteTo to take precedence.
type bodyReads struct{ w io.Writer }

func (b bodyReads) Write(p []byte) (int, error) {
	return b.w.Write(p) //nolint:wrapcheck // the workspace's own error
}

func (b bodyReads) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(b.w, workspace.RetryableReads(r)) //nolint:wrapcheck // the workspace's own error, or a marked read
}

func (e *CI) escapePath(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return strings.Join(segments, "/")
}
