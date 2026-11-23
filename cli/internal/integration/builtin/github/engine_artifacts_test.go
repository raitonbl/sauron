package github

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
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
		{"an artifact", func(e *CI) error { return e.JobShouldHaveAnArtifact(t.Context(), "build", "report") }},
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
			require.ErrorIs(t, err, ErrUnsupported)
		})
	}
}

func TestEngineWorkflowShouldHaveAnArtifact(t *testing.T) {
	tests := []struct {
		name     string
		artifact string
		status   int
		wantErr  error
		wantText string
	}{
		{name: "an artifact of the run", artifact: "report", status: http.StatusOK},
		{name: "a missing artifact", artifact: "sbom", status: http.StatusOK, wantErr: expect.ErrNotMet},
		{name: "GitHub fails", artifact: "report", status: http.StatusInternalServerError, wantText: "artifacts of run 901"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})
				f.on("GET", "/actions/runs/901/artifacts", tt.status, map[string]any{"artifacts": []map[string]any{{"name": "report"}}})

				// Act
				err := e.WorkflowShouldHaveAnArtifact(ctx, tt.artifact)

				// Assert
				if tt.wantText != "" {
					require.ErrorContains(t, err, tt.wantText)
					return
				}
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

// artifact is one artifact of testRun as GitHub lists it.
func artifact(id int64, name, created string, expired bool) map[string]any {
	return map[string]any{
		"id": id, "name": name, "size_in_bytes": 7, "expired": expired,
		"created_at": created, "digest": "sha256:" + name,
	}
}

func TestEngineWorkflowArtifact(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		list     []map[string]any
		want     service.Artifact
		wantErr  error
		wantText string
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
			name:     "an artifact that has expired",
			status:   "completed",
			list:     []map[string]any{artifact(3, "dist", "2026-03-01T00:00:00Z", true)},
			wantText: `github: artifact "dist" of run 901 has expired`,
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
				case tt.wantText != "":
					require.EqualError(t, err, tt.wantText)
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

func TestEngineWorkflowArtifactFetch(t *testing.T) {
	tests := []struct {
		name          string
		zipStatus     int
		blobStatus    int
		want          string
		blobReset     bool
		wantRetryable bool
		wantErr       bool
	}{
		{name: "the content of the signed URL", zipStatus: http.StatusFound, blobStatus: http.StatusOK, want: "PK-dist"},
		{name: "GitHub fails to sign", zipStatus: http.StatusBadGateway, wantErr: true, wantRetryable: true},
		{name: "GitHub refuses to sign", zipStatus: http.StatusGone, wantErr: true},
		{name: "the storage fails", zipStatus: http.StatusFound, blobStatus: http.StatusServiceUnavailable, wantErr: true, wantRetryable: true},
		{name: "the storage throttles", zipStatus: http.StatusFound, blobStatus: http.StatusTooManyRequests, wantErr: true, wantRetryable: true},
		{name: "the signature has expired", zipStatus: http.StatusFound, blobStatus: http.StatusForbidden, wantErr: true},
		{name: "the storage resets the connection", zipStatus: http.StatusFound, blobReset: true, wantErr: true, wantRetryable: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})
				f.on("GET", "/actions/runs/901/artifacts", http.StatusOK, map[string]any{"artifacts": []map[string]any{artifact(2, "dist", "2026-02-01T00:00:00Z", false)}})
				// The API client carries a token and the downloads go through another client,
				// as in production, so a token reaching the storage would show.
				tokened, err := gh.NewClient(gh.WithHTTPClient(&http.Client{Transport: inProcess{f.mux}}), gh.WithURLs(new("https://github.test/"), nil), gh.WithAuthToken("s3cret"))
				require.NoError(t, err)
				e.client = tokened
				e.downloads = &http.Client{Transport: inProcess{f.mux}}
				if tt.blobReset {
					e.downloads = &http.Client{Transport: resetting{}}
				}
				f.handle("GET", "/actions/artifacts/2/zip", func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, "Bearer s3cret", r.Header.Get("Authorization"), "the API gets the token")
					w.Header().Set("Location", "https://blob.test/signed/2?sig=SIGNATURE")
					w.WriteHeader(tt.zipStatus)
				})
				f.mux.HandleFunc("GET blob.test/signed/2", func(w http.ResponseWriter, r *http.Request) {
					assert.Empty(t, r.Header.Get("Authorization"), "the signed URL gets no token")
					w.WriteHeader(tt.blobStatus)
					_, _ = w.Write([]byte("PK-dist"))
				})
				a, err := e.WorkflowArtifact(ctx, "dist")
				require.NoError(t, err)
				var buf bytes.Buffer

				// Act
				err = a.Fetch(ctx, &buf)

				// Assert
				if !tt.wantErr {
					require.NoError(t, err)
					assert.Equal(t, tt.want, buf.String())
					return
				}
				require.Error(t, err)
				assert.Contains(t, err.Error(), "github: ")
				assert.NotContains(t, err.Error(), "SIGNATURE", "the signed URL's query stays out of the error")
				assert.Equal(t, tt.wantRetryable, errors.Is(err, workspace.ErrRetryable), err.Error())
			})
		})
	}
}

// resetting is a transport whose every connection is reset.
type resetting struct{}

func (resetting) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection reset by peer")
}
