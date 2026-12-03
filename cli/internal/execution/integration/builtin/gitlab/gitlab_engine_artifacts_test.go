package gitlab

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

func TestEngineWorkflowArtifactIsUnsupported(t *testing.T) {
	// Arrange
	api, _ := newWorkflowEngine(t)

	// Act
	_, err := api.WorkflowArtifact(t.Context(), "dist")

	// Assert
	require.ErrorIs(t, err, errUnsupported)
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
				requests := 0
				api, tc := newWorkflowEngine(t)
				tc.rt.On("RoundTrip", mock.Anything).Return(func(r *http.Request) (*http.Response, error) {
					requests++
					assert.Equal(t, tt.path, r.URL.EscapedPath())
					return response(http.StatusOK, nil, "PK-app")(r)
				})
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
				requests := 0
				api, tc := newWorkflowEngine(t)
				tc.rt.On("RoundTrip", mock.Anything).Return(func(r *http.Request) (*http.Response, error) {
					requests++
					return response(tt.status, nil, "PK-app")(r)
				})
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

func TestEngineStreamTruncatedBody(t *testing.T) {
	failing := &builtinmock.MockBasedWriter{}
	failing.On("Write", mock.Anything).Return(0, errBoom)
	tests := []struct {
		name          string
		w             io.Writer
		wantErr       error
		wantRetryable bool
	}{
		{name: "a body cut short", w: &bytes.Buffer{}, wantErr: io.ErrUnexpectedEOF, wantRetryable: true},
		{name: "a write that fails", w: failing, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tc := newMockedGitLab(t)
			tc.rt.On("RoundTrip", mock.Anything).Return(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Status:        "200 OK",
					Proto:         "HTTP/1.1",
					Header:        http.Header{},
					Body:          &chunkedBody{parts: []string{"PK"}, end: io.ErrUnexpectedEOF},
					ContentLength: 10,
					Request:       r,
				}, nil
			})
			api := NewCI(tc.client, openState(t))

			// Act
			err := api.stream(t.Context(), "projects/7/jobs/1/artifacts", tt.w)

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
				api, tc := newWorkflowEngine(t)
				target, err := url.Parse(tt.location)
				require.NoError(t, err)
				tc.rt.On("RoundTrip", request(http.MethodGet, "gitlab.test/api/v4/projects/7/jobs/1/artifacts")).
					Return(response(http.StatusFound, http.Header{"Location": {tt.location}}, ""))
				tc.rt.On("RoundTrip", request(http.MethodGet, target.Host+target.Path)).Return(func(r *http.Request) (*http.Response, error) {
					gotToken, gotReferer = r.Header.Get("Private-Token"), r.Header.Get("Referer")
					return response(http.StatusOK, nil, "PK-app")(r)
				})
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
			require.ErrorIs(t, err, errUnsupported)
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
	spaced := func(api *CI, ctx context.Context) error {
		return api.JobShouldHaveTheArtifacts(ctx, "build", []string{"dist/app #1.zip"})
	}
	// stored holds the escaped paths the server has, under /api/v4/projects/7/jobs/1/artifacts/.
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
		{name: "a path checked escaped, as it is fetched", sentence: spaced, polls: [][]*gl.Job{done}, stored: map[string]bool{"dist/app%20%231.zip": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				tc.rt.On("RoundTrip", mock.Anything).Return(func(r *http.Request) (*http.Response, error) {
					if tt.stored[strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/projects/7/jobs/1/artifacts/")] {
						return response(http.StatusOK, nil, "PK-app")(r)
					}
					return response(http.StatusNotFound, nil, `{"message":"404 Not Found"}`)(r)
				})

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
