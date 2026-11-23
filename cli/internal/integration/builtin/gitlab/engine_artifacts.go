package gitlab

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

// WorkflowArtifact is an error: GitLab stores artifacts on jobs.
func (*CI) WorkflowArtifact(context.Context, string) (service.Artifact, error) {
	return service.Artifact{}, errWorkflowArtifacts
}

// JobArtifact is the file at path in the artifacts of each job named job, once they
// have finished.
func (e *CI) JobArtifact(ctx context.Context, job, file string) ([]service.Artifact, error) {
	return e.jobArtifacts(ctx, job, func(j expect.Job) service.Artifact {
		return service.Artifact{
			Key:  fmt.Sprintf("gitlab:job/%d/%s", j.ID, file),
			Name: path.Base(file),
			Fetch: func(ctx context.Context, w io.Writer) error {
				return e.stream(ctx, fmt.Sprintf("projects/%d/jobs/%d/artifacts/%s", e.state.project.ID, j.ID, escapePath(file)), w)
			},
		}
	})
}

// JobArtifacts is the artifacts archive of each job named job, once they have finished.
func (e *CI) JobArtifacts(ctx context.Context, job string) ([]service.Artifact, error) {
	return e.jobArtifacts(ctx, job, func(j expect.Job) service.Artifact {
		return service.Artifact{
			Key:  fmt.Sprintf("gitlab:job/%d", j.ID),
			Name: "artifacts.zip",
			Fetch: func(ctx context.Context, w io.Writer) error {
				return e.stream(ctx, fmt.Sprintf("projects/%d/jobs/%d/artifacts", e.state.project.ID, j.ID), w)
			},
		}
	})
}

// jobArtifacts waits until every job named job has finished, since artifacts are
// uploaded at its end, and describes the artifact of each.
func (e *CI) jobArtifacts(ctx context.Context, job string, of func(expect.Job) service.Artifact) ([]service.Artifact, error) {
	var found []service.Artifact
	err := e.AwaitJobs(ctx, job, func(_ int64, jobs []expect.Job) (string, bool, error) {
		if pending, done, err := expect.AllFinished(jobs); err != nil || !done {
			return pending, false, err
		}
		found = make([]service.Artifact, len(jobs))
		for i, j := range jobs {
			found[i] = of(j)
		}
		return "", true, nil
	})
	return found, err //nolint:wrapcheck // the expectation names the job
}

// noRetry leaves the retries to the workspace, so http.download.max_attempts is the only
// bound.
func noRetry(context.Context, *http.Response, error) (bool, error) { return false, nil }

// stream writes what GitLab answers at the API path p to w, in one attempt.
func (e *CI) stream(ctx context.Context, p string, w io.Writer) error {
	req, err := e.client.NewRequest(http.MethodGet, p, nil, []gl.RequestOptionFunc{gl.WithContext(ctx), gl.WithRequestRetry(noRetry)})
	if err != nil {
		return fmt.Errorf("gitlab: %s: %w", p, err)
	}
	out := &writeErrors{w: w}
	resp, err := e.client.Do(req, out)
	if err == nil {
		return nil
	}
	err = fmt.Errorf("gitlab: %s: %w", p, err)
	switch {
	case out.err != nil:
		return err
	case resp == nil || resp.Response == nil || resp.StatusCode == http.StatusOK || workspace.RetryableStatus(resp.StatusCode):
		// No answer, an answer cut short, or a status another attempt may not meet.
		return workspace.Retryable(err)
	default:
		return err
	}
}

// writeErrors keeps the error of writing to w, which no other attempt fixes.
type writeErrors struct {
	w   io.Writer
	err error
}

func (o *writeErrors) Write(p []byte) (int, error) {
	n, err := o.w.Write(p)
	if err != nil {
		o.err = err
	}
	return n, err //nolint:wrapcheck // the workspace's own error
}

// escapePath escapes each segment of an artifact's path, keeping its slashes.
func escapePath(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return strings.Join(segments, "/")
}
