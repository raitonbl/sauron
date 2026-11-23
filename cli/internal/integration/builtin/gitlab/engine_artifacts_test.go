package gitlab

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
)

// inProcess serves requests with a handler in the test's goroutine: no socket, and no
// goroutine left behind, so it works inside a synctest bubble.
type inProcess struct {
	h http.Handler
}

func (p inProcess) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	p.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// newStreamingEngine is newWorkflowEngine on a real client, so that what it streams
// with NewRequest and Do is served by mux, in-process; its Jobs and Pipelines services
// are tc's mocks.
func newStreamingEngine(t *testing.T, mux *http.ServeMux) (*CI, *gltest.TestClient) {
	t.Helper()
	tc := gltest.NewTestClient(t)
	c, err := gl.NewClient("token", gl.WithBaseURL("https://gitlab.test/api/v4"), gl.WithHTTPClient(NewHTTPClient(&http.Client{Transport: inProcess{mux}})))
	require.NoError(t, err)
	c.Jobs, c.Pipelines = tc.MockJobs, tc.MockPipelines
	api := NewCI(c, openState(t))
	api.state.project = testProject
	require.NoError(t, api.Started(testPipeline, "", ""))
	api.state.undo = lifecycle.Undo{} // as if an earlier test step had created it
	return api, tc
}

func TestEngineWorkflowArtifactIsUnsupported(t *testing.T) {
	// Arrange
	api, _ := newWorkflowEngine(t)

	// Act
	_, err := api.WorkflowArtifact(t.Context(), "dist")

	// Assert
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestEngineJobArtifacts(t *testing.T) {
	member := func(id int64, values, status string) *gl.Job {
		return &gl.Job{ID: id, Name: "test: [" + values + "]", Status: status}
	}
	tests := []struct {
		name    string
		job     string
		find    func(*CI, context.Context, string) ([]service.Artifact, error)
		polls   [][]*gl.Job
		want    []service.Artifact
		wantErr error
	}{
		{
			name: "a file of a finished job",
			job:  "build",
			find: func(e *CI, ctx context.Context, job string) ([]service.Artifact, error) {
				return e.JobArtifact(ctx, job, "dist/app.zip")
			},
			polls: [][]*gl.Job{{{ID: 1, Name: "build", Status: "running"}}, {{ID: 1, Name: "build", Status: "success"}}},
			want:  []service.Artifact{{Key: "gitlab:job/1/dist/app.zip", Name: "app.zip"}},
		},
		{
			name:  "the archive of a failed job",
			job:   "build",
			find:  (*CI).JobArtifacts,
			polls: [][]*gl.Job{{{ID: 1, Name: "build", Status: "failed"}}},
			want:  []service.Artifact{{Key: "gitlab:job/1", Name: "artifacts.zip"}},
		},
		{
			name: "a file of each matrix member",
			job:  "test",
			find: func(e *CI, ctx context.Context, job string) ([]service.Artifact, error) {
				return e.JobArtifact(ctx, job, "report.xml")
			},
			polls: [][]*gl.Job{{member(1, "a", "success"), member(2, "b", "success")}},
			want:  []service.Artifact{{Key: "gitlab:job/1/report.xml", Name: "report.xml"}, {Key: "gitlab:job/2/report.xml", Name: "report.xml"}},
		},
		{
			name:    "the job never finishes",
			job:     "build",
			find:    (*CI).JobArtifacts,
			polls:   [][]*gl.Job{{{ID: 1, Name: "build", Status: "running"}}},
			wantErr: watch.ErrExpired,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)

				// Act
				got, err := tt.find(api, ctx, tt.job)

				// Assert
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
					return
				}
				require.NoError(t, err)
				for i := range got {
					assert.NotNil(t, got[i].Fetch)
					got[i].Fetch = nil
				}
				assert.Equal(t, tt.want, got)
			})
		})
	}
}

func TestEngineJobArtifactsFetch(t *testing.T) {
	tests := []struct {
		name          string
		find          func(*CI, context.Context) ([]service.Artifact, error)
		path          string
		status        int
		want          string
		wantRetryable bool
		wantErr       bool
	}{
		{
			name: "a file of the job's artifacts",
			find: func(e *CI, ctx context.Context) ([]service.Artifact, error) {
				return e.JobArtifact(ctx, "build", "dist/app v1.zip")
			},
			path:   "/api/v4/projects/7/jobs/1/artifacts/dist/app%20v1.zip",
			status: http.StatusOK, want: "PK-app",
		},
		{
			name:   "the job's archive",
			find:   func(e *CI, ctx context.Context) ([]service.Artifact, error) { return e.JobArtifacts(ctx, "build") },
			path:   "/api/v4/projects/7/jobs/1/artifacts",
			status: http.StatusOK, want: "PK-app",
		},
		{
			name:   "GitLab fails, once",
			find:   func(e *CI, ctx context.Context) ([]service.Artifact, error) { return e.JobArtifacts(ctx, "build") },
			path:   "/api/v4/projects/7/jobs/1/artifacts",
			status: http.StatusServiceUnavailable, wantErr: true, wantRetryable: true,
		},
		{
			name:   "GitLab throttles",
			find:   func(e *CI, ctx context.Context) ([]service.Artifact, error) { return e.JobArtifacts(ctx, "build") },
			path:   "/api/v4/projects/7/jobs/1/artifacts",
			status: http.StatusTooManyRequests, wantErr: true, wantRetryable: true,
		},
		{
			name: "a missing file",
			find: func(e *CI, ctx context.Context) ([]service.Artifact, error) {
				return e.JobArtifact(ctx, "build", "dist/app.zip")
			},
			path:   "/api/v4/projects/7/jobs/1/artifacts/dist/app.zip",
			status: http.StatusNotFound, wantErr: true,
		},
		{
			name:   "a forbidden archive",
			find:   func(e *CI, ctx context.Context) ([]service.Artifact, error) { return e.JobArtifacts(ctx, "build") },
			path:   "/api/v4/projects/7/jobs/1/artifacts",
			status: http.StatusForbidden, wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				mux, requests := http.NewServeMux(), 0
				mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
					requests++
					assert.Equal(t, tt.path, r.URL.EscapedPath())
					w.WriteHeader(tt.status)
					_, _ = w.Write([]byte("PK-app"))
				})
				api, tc := newStreamingEngine(t, mux)
				expectJobs(tc, []*gl.Job{{ID: 1, Name: "build", Status: "success"}})
				artifacts, err := tt.find(api, ctx)
				require.NoError(t, err)
				require.Len(t, artifacts, 1)
				var buf bytes.Buffer

				// Act
				err = artifacts[0].Fetch(ctx, &buf)

				// Assert
				assert.Equal(t, 1, requests, "the client does not retry: the workspace does")
				if !tt.wantErr {
					require.NoError(t, err)
					assert.Equal(t, tt.want, buf.String())
					return
				}
				require.Error(t, err)
				assert.Contains(t, err.Error(), "gitlab: ")
				assert.Equal(t, tt.wantRetryable, errors.Is(err, workspace.ErrRetryable), err.Error())
			})
		})
	}
}

func TestEngineJobArtifactsRedirect(t *testing.T) {
	tests := []struct {
		name      string
		location  string
		wantToken string
	}{
		{name: "to another host, the storage: the token stays with GitLab", location: "https://storage.other/blob?sig=abc"},
		{name: "to another scheme on GitLab's host: the token is not sent in clear", location: "http://gitlab.test/blob?sig=abc"},
		{name: "on GitLab's host: the token follows", location: "https://gitlab.test/blob?sig=abc", wantToken: "token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				var gotToken, gotReferer string
				mux := http.NewServeMux()
				mux.HandleFunc("/api/v4/projects/7/jobs/1/artifacts", func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, tt.location, http.StatusFound)
				})
				mux.HandleFunc("/blob", func(w http.ResponseWriter, r *http.Request) {
					gotToken, gotReferer = r.Header.Get("Private-Token"), r.Header.Get("Referer")
					_, _ = w.Write([]byte("PK-app"))
				})
				api, tc := newStreamingEngine(t, mux)
				expectJobs(tc, []*gl.Job{{ID: 1, Name: "build", Status: "success"}})
				artifacts, err := api.JobArtifacts(ctx, "build")
				require.NoError(t, err)
				var buf bytes.Buffer

				// Act
				err = artifacts[0].Fetch(ctx, &buf)

				// Assert
				require.NoError(t, err)
				assert.Equal(t, "PK-app", buf.String())
				assert.Equal(t, tt.wantToken, gotToken)
				if tt.wantToken == "" {
					assert.Empty(t, gotReferer, "the referer names the API path")
				}
			})
		})
	}
}
