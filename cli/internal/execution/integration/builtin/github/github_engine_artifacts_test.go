package github

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

func TestEngineWorkflowShouldHaveTheArtifacts(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		want    []string
		wantErr error
	}{
		{name: "every artifact", status: "completed", want: []string{"report", "coverage"}},
		{name: "a missing artifact", status: "completed", want: []string{"report", "sbom"}, wantErr: expect.ErrNotMet},
		{name: "the run never finishes", status: "in_progress", want: []string{"report"}, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": tt.status, "conclusion": "success"})
				f.on("GET", "/actions/runs/901/artifacts", http.StatusOK, map[string]any{"artifacts": []map[string]any{{"name": "report"}, {"name": "coverage"}}})

				// Act
				err := e.WorkflowShouldHaveTheArtifacts(ctx, tt.want)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineJobArtifactsAreUnsupported(t *testing.T) {
	tests := []struct {
		name  string
		check func(*CI) error
	}{
		{"the artifacts", func(e *CI) error {
			return e.JobShouldHaveTheArtifacts(t.Context(), "build", []string{"report"})
		}},
		{"an artifact's file to download", func(e *CI) error {
			_, err := e.JobArtifact(t.Context(), "build", "dist/app.zip")
			return err
		}},
		{"the artifacts to download", func(e *CI) error {
			_, err := e.JobArtifacts(t.Context(), "build")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newWorkflowEngine(t)

			// Act
			err := tt.check(e)

			// Assert
			require.ErrorIs(t, err, errUnsupported)
		})
	}
}

func TestEngineWorkflowShouldHaveTheArtifactsFailsWhenGitHubFails(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		e, f := newWorkflowEngine(t)
		f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})
		f.on("GET", "/actions/runs/901/artifacts", http.StatusInternalServerError, map[string]any{})

		// Act
		err := e.WorkflowShouldHaveTheArtifacts(ctx, []string{"report"})

		// Assert
		require.ErrorContains(t, err, "artifacts of run 901")
	})
}

func artifact(id int64, name, created string, expired bool) map[string]any {
	return map[string]any{
		"id": id, "name": name, "size_in_bytes": 7, "expired": expired,
		"created_at": created, "digest": "sha256:" + name,
	}
}

func TestEngineWorkflowArtifact(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		list    []map[string]any
		want    service.Artifact
		wantErr error
		wantMsg string
	}{
		{
			name:   "the newest artifact that has not expired",
			status: "completed",
			list: []map[string]any{
				artifact(1, "dist", "2026-01-01T00:00:00Z", false),
				artifact(2, "dist", "2026-02-01T00:00:00Z", false),
				artifact(3, "dist", "2026-03-01T00:00:00Z", true),
				artifact(4, "report", "2026-04-01T00:00:00Z", false),
			},
			want: service.Artifact{Key: "github:artifact/2", Name: "dist.zip", Size: 7, Digest: "sha256:dist"},
		},
		{
			name:    "an artifact that has expired",
			status:  "completed",
			list:    []map[string]any{artifact(3, "dist", "2026-03-01T00:00:00Z", true)},
			wantMsg: `github: artifact "dist" of run 901 has expired`,
		},
		{
			name:    "a missing artifact",
			status:  "completed",
			list:    []map[string]any{artifact(4, "report", "2026-04-01T00:00:00Z", false)},
			wantErr: expect.ErrNotMet,
		},
		{
			name:    "the run never finishes",
			status:  "in_progress",
			wantErr: watch.ErrExpired,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": tt.status, "conclusion": "success"})
				f.on("GET", "/actions/runs/901/artifacts", http.StatusOK, map[string]any{"artifacts": tt.list})

				// Act
				got, err := e.WorkflowArtifact(ctx, "dist")

				// Assert
				switch {
				case tt.wantMsg != "":
					require.EqualError(t, err, tt.wantMsg)
				case tt.wantErr != nil:
					require.ErrorIs(t, err, tt.wantErr)
				default:
					require.NoError(t, err)
					assert.NotNil(t, got.Fetch)
					got.Fetch = nil
					assert.Equal(t, tt.want, got)
				}
			})
		})
	}
}

// Serves artifact 2's zip as a redirect to a signed URL. The API client carries a token and the
// downloads go through another client, as in production, so a token reaching the storage shows.
func signArtifact(t *testing.T, e *CI, f *mockedGitHub, zipStatus, blobStatus int) {
	t.Helper()
	f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})
	f.on("GET", "/actions/runs/901/artifacts", http.StatusOK, map[string]any{"artifacts": []map[string]any{artifact(2, "dist", "2026-02-01T00:00:00Z", false)}})
	tokened, err := gh.NewClient(gh.WithHTTPClient(&http.Client{Transport: f.rt}), gh.WithURLs(new("https://github.test/"), nil), gh.WithAuthToken("s3cret"))
	require.NoError(t, err)
	e.client = tokened
	e.signedURLClient = &http.Client{Transport: f.rt}
	f.respond("GET", "/actions/artifacts/2/zip", func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, "Bearer s3cret", r.Header.Get("Authorization"), "the API gets the token")
		return redirectTo(zipStatus, "https://blob.test/signed/2?sig=SIGNATURE")(r)
	})
	f.rt.On("RoundTrip", request("GET", "blob.test/signed/2")).Return(func(r *http.Request) (*http.Response, error) {
		assert.Empty(t, r.Header.Get("Authorization"), "the signed URL gets no token")
		return response(blobStatus, nil, "PK-dist")(r)
	})
}

func TestEngineWorkflowArtifactFetch(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		e, f := newWorkflowEngine(t)
		signArtifact(t, e, f, http.StatusFound, http.StatusOK)
		a, err := e.WorkflowArtifact(ctx, "dist")
		require.NoError(t, err)
		var buf bytes.Buffer

		// Act
		err = a.Fetch(ctx, &buf)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "PK-dist", buf.String(), "the content of the signed URL")
	})
}

func TestEngineWorkflowArtifactFetchFails(t *testing.T) {
	tests := []struct {
		name          string
		zipStatus     int
		blobStatus    int
		setup         func(*testing.T, *CI)
		wantErr       error
		wantRetryable bool
	}{
		{name: "GitHub fails to sign", zipStatus: http.StatusBadGateway, wantRetryable: true},
		{name: "GitHub has no such artifact", zipStatus: http.StatusNotFound, wantErr: service.ErrNotFound},
		{name: "the storage has no such blob", zipStatus: http.StatusFound, blobStatus: http.StatusNotFound, wantErr: service.ErrNotFound},
		{name: "GitHub refuses to sign", zipStatus: http.StatusGone},
		{name: "the storage fails", zipStatus: http.StatusFound, blobStatus: http.StatusServiceUnavailable, wantRetryable: true},
		{name: "the storage throttles", zipStatus: http.StatusFound, blobStatus: http.StatusTooManyRequests, wantRetryable: true},
		{name: "the signature has expired", zipStatus: http.StatusFound, blobStatus: http.StatusForbidden},
		{
			name:          "the storage resets the connection",
			zipStatus:     http.StatusFound,
			setup:         resetsTheConnection,
			wantRetryable: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				signArtifact(t, e, f, tt.zipStatus, tt.blobStatus)
				if tt.setup != nil {
					tt.setup(t, e)
				}
				a, err := e.WorkflowArtifact(ctx, "dist")
				require.NoError(t, err)
				var buf bytes.Buffer

				// Act
				err = a.Fetch(ctx, &buf)

				// Assert
				require.ErrorContains(t, err, "github: ")
				assert.NotContains(t, err.Error(), "SIGNATURE", "the signed URL's query stays out of the error")
				assert.Equal(t, tt.wantRetryable, errors.Is(err, workspace.ErrRetryable), err.Error())
				assert.Equal(t, tt.wantErr != nil, errors.Is(err, service.ErrNotFound), err.Error())
			})
		})
	}
}

func resetsTheConnection(t *testing.T, e *CI) {
	rt := &builtinmock.MockBasedRoundTripper{}
	rt.Test(t)
	rt.On("RoundTrip", mock.Anything).Return(func(*http.Request) (*http.Response, error) { return nil, errBoom })
	e.signedURLClient = &http.Client{Transport: rt}
}
