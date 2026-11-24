package gitlab

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
)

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
	started(t, api)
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
			inBubble(t, func(t *testing.T, ctx context.Context) {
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
		name string
		find func(*CI, context.Context) ([]service.Artifact, error)
		path string
	}{
		{
			name: "a file of the job's artifacts",
			find: func(e *CI, ctx context.Context) ([]service.Artifact, error) {
				return e.JobArtifact(ctx, "build", "dist/app v1.zip")
			},
			path: "/api/v4/projects/7/jobs/1/artifacts/dist/app%20v1.zip",
		},
		{
			name: "the job's archive",
			find: func(e *CI, ctx context.Context) ([]service.Artifact, error) { return e.JobArtifacts(ctx, "build") },
			path: "/api/v4/projects/7/jobs/1/artifacts",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				mux, requests := http.NewServeMux(), 0
				mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
					requests++
					assert.Equal(t, tt.path, r.URL.EscapedPath())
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
				require.NoError(t, err)
				assert.Equal(t, 1, requests, "the client does not retry: the workspace does")
				assert.Equal(t, "PK-app", buf.String())
			})
		})
	}
}

func TestEngineJobArtifactsFetchFails(t *testing.T) {
	archive := func(e *CI, ctx context.Context) ([]service.Artifact, error) { return e.JobArtifacts(ctx, "build") }
	tests := []struct {
		name          string
		find          func(*CI, context.Context) ([]service.Artifact, error)
		status        int
		wantErr       error
		wantMsg       string
		wantRetryable bool
	}{
		{name: "GitLab fails, once", find: archive, status: http.StatusServiceUnavailable, wantMsg: "gitlab: projects/7/jobs/1/artifacts", wantRetryable: true},
		{name: "GitLab throttles", find: archive, status: http.StatusTooManyRequests, wantMsg: "gitlab: projects/7/jobs/1/artifacts", wantRetryable: true},
		{
			name: "a missing file",
			find: func(e *CI, ctx context.Context) ([]service.Artifact, error) {
				return e.JobArtifact(ctx, "build", "dist/app.zip")
			},
			status:  http.StatusNotFound,
			wantErr: service.ErrNotFound,
			wantMsg: "gitlab: projects/7/jobs/1/artifacts/dist/app.zip",
		},
		{name: "a forbidden archive", find: archive, status: http.StatusForbidden, wantMsg: "gitlab: projects/7/jobs/1/artifacts"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				mux, requests := http.NewServeMux(), 0
				mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
					requests++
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
				require.ErrorContains(t, err, tt.wantMsg)
				assert.Equal(t, 1, requests, "the client does not retry: the workspace does")
				assert.Equal(t, tt.wantRetryable, errors.Is(err, workspace.ErrRetryable), err.Error())
				assert.Equal(t, tt.wantErr != nil, errors.Is(err, service.ErrNotFound), err.Error())
			})
		})
	}
}

// TestEngineStreamBody runs on a socket: only a real body shows how client-go copies it.
func TestEngineStreamBody(t *testing.T) {
	tests := []struct {
		name          string
		w             io.Writer
		wantErr       error
		wantRetryable bool
	}{
		{name: "a body cut short", w: &bytes.Buffer{}, wantErr: io.ErrUnexpectedEOF, wantRetryable: true},
		{name: "a write that fails", w: failingWriter{}, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "10")
				_, _ = w.Write([]byte("PK"))
			}))
			t.Cleanup(srv.Close)
			c, err := gl.NewClient("token", gl.WithBaseURL(srv.URL+"/api/v4"), gl.WithHTTPClient(NewHTTPClient(srv.Client())))
			require.NoError(t, err)
			api := NewCI(c, openState(t))

			// Act
			err = api.stream(t.Context(), "projects/7/jobs/1/artifacts", tt.w)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, "gitlab: projects/7/jobs/1/artifacts: ")
			assert.Equal(t, tt.wantRetryable, errors.Is(err, workspace.ErrRetryable), err.Error())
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
			inBubble(t, func(t *testing.T, ctx context.Context) {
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

func TestEngineWorkflowArtifactsAreUnsupported(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(*CI) error
	}{
		{"the artifacts", func(a *CI) error { return a.WorkflowShouldHaveTheArtifacts(t.Context(), []string{"report"}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, _ := newWorkflowEngine(t)

			// Act
			err := tt.sentence(api)

			// Assert
			require.ErrorIs(t, err, ErrUnsupported)
			assert.ErrorContains(t, err, "artifacts belong to jobs")
		})
	}
}

func TestEngineJobShouldHaveArtifacts(t *testing.T) {
	done := []*gl.Job{{ID: 1, Name: "build", Status: "success"}}
	one := func(api *CI, ctx context.Context) error {
		return api.JobShouldHaveTheArtifacts(ctx, "build", []string{"dist/app.tgz"})
	}
	table := func(api *CI, ctx context.Context) error {
		return api.JobShouldHaveTheArtifacts(ctx, "build", []string{"dist/app.tgz", "report.xml"})
	}
	tests := []struct {
		name     string
		sentence func(*CI, context.Context) error
		polls    [][]*gl.Job
		stored   map[string]bool
		wantErr  error
	}{
		{name: "an artifact the job stored", sentence: one, polls: [][]*gl.Job{{{ID: 1, Name: "build", Status: "running"}}, done}, stored: map[string]bool{"dist/app.tgz": true}},
		{name: "an artifact the job did not store", sentence: one, polls: [][]*gl.Job{done}, stored: map[string]bool{}, wantErr: expect.ErrNotMet},
		{name: "every artifact of a table", sentence: table, polls: [][]*gl.Job{done}, stored: map[string]bool{"dist/app.tgz": true, "report.xml": true}},
		{name: "one artifact of a table missing", sentence: table, polls: [][]*gl.Job{done}, stored: map[string]bool{"dist/app.tgz": true}, wantErr: expect.ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				for path := range tt.stored {
					tc.MockJobs.EXPECT().
						DownloadSingleArtifactsFile(testProject.ID, int64(1), path, gomock.Any()).
						Return(bytes.NewReader(nil), &gl.Response{}, nil).
						AnyTimes()
				}
				tc.MockJobs.EXPECT().
					DownloadSingleArtifactsFile(testProject.ID, int64(1), gomock.Any(), gomock.Any()).
					Return(nil, &gl.Response{}, gl.ErrNotFound).
					AnyTimes()

				// Act
				err := tt.sentence(api, ctx)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.ErrorContains(t, err, "has no artifact")
				}
			})
		})
	}
}
