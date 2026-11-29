package github

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/integration/service/lifecycle"
)

// at returns a time some minutes after a fixed start.
func at(minutes int) time.Time {
	return time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
}

func stamp(minutes int) *gh.Timestamp {
	return &gh.Timestamp{Time: at(minutes)}
}

func TestMatchesRef(t *testing.T) {
	tests := []struct {
		ref, name string
		want      bool
	}{
		{"build", "build", true},
		{"build", "build (linux, 18)", true},
		{"build", "build-docs", false},
		{"build[linux, 18]", "build (linux, 18)", true},
		{"build[linux, 18]", "build (linux, 20)", false},
		{"build[linux", "build (linux, 18)", false},
	}
	for _, tt := range tests {
		t.Run(tt.ref+"/"+tt.name, func(t *testing.T) {
			// Arrange
			ref, name := tt.ref, tt.name

			// Act
			got := source{}.matchesRef(ref, name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToJob(t *testing.T) {
	started, finished := at(0), at(3)
	tests := []struct {
		name string
		job  *gh.WorkflowJob
		want expect.Job
	}{
		{
			name: "a finished job",
			job:  &gh.WorkflowJob{ID: new(int64(5)), Name: new("build"), Status: new("completed"), Conclusion: new("success"), StartedAt: stamp(0), CompletedAt: stamp(3)},
			want: expect.Job{ID: 5, Name: "build", Status: service.StatusSucceeded, StartedAt: &started, FinishedAt: &finished, Duration: 3 * time.Minute},
		},
		{
			name: "a queued job drops GitHub's start stamp",
			job:  &gh.WorkflowJob{Name: new("test"), Status: new("queued"), StartedAt: stamp(0)},
			want: expect.Job{Name: "test", Status: service.StatusPending},
		},
		{
			name: "a waiting job starts MANUAL",
			job:  &gh.WorkflowJob{Name: new("deploy"), Status: new("waiting"), StartedAt: stamp(0)},
			want: expect.Job{Name: "deploy", Status: service.StatusWaiting, Start: service.StartManual},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			job := tt.job

			// Act
			got := source{}.toJob(job)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToRun(t *testing.T) {
	tests := []struct {
		name    string
		run     *gh.WorkflowRun
		want    expect.Run
		wantErr error
	}{
		{name: "a running run", run: &gh.WorkflowRun{Status: new("in_progress"), RunStartedAt: stamp(0), UpdatedAt: stamp(2)}, want: expect.Run{Status: service.StatusRunning}},
		{
			name: "a completed run",
			run:  &gh.WorkflowRun{Status: new("completed"), Conclusion: new("failure"), RunStartedAt: stamp(1), UpdatedAt: stamp(6)},
			want: expect.Run{Status: service.StatusFailed, Duration: 5 * time.Minute},
		},
		{name: "a neutral run", run: &gh.WorkflowRun{Status: new("completed"), Conclusion: new("neutral")}, wantErr: errNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := tt.run

			// Act
			got := source{}.toRun(r)

			// Assert
			require.ErrorIs(t, got.StatusErr, tt.wantErr)
			got.StatusErr = nil
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSourceJobsReadsEveryPage(t *testing.T) {
	// Arrange
	e, f := newWorkflowEngine(t)
	f.handle("GET", "/actions/runs/901/jobs", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "latest", r.URL.Query().Get("filter"))
		if r.URL.Query().Get("page") == "2" {
			reply(w, http.StatusOK, map[string]any{"jobs": []map[string]any{{"name": "b", "status": "queued"}}})
			return
		}
		w.Header().Set("Link", `<https://github.test`+repoPath+`/actions/runs/901/jobs?page=2>; rel="next"`)
		reply(w, http.StatusOK, map[string]any{"jobs": []map[string]any{{"name": "a", "status": "queued"}}})
	})

	// Act
	jobs, err := source{e}.Jobs(t.Context(), testRun, true)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []expect.Job{{Name: "a", Status: service.StatusPending}, {Name: "b", Status: service.StatusPending}}, jobs)
}

func TestSourceLog(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   string
	}{
		{name: "a finished job's log", status: http.StatusFound, want: "built ok\n"},
		{name: "a log GitHub does not have", status: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newWorkflowEngine(t)
			f.handle("GET", "/actions/jobs/5/logs", func(w http.ResponseWriter, r *http.Request) {
				if tt.status == http.StatusFound {
					http.Redirect(w, r, "https://logs.github.test/5", http.StatusFound)
					return
				}
				reply(w, tt.status, notFound)
			})
			f.mux.HandleFunc("GET logs.github.test/5", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("built ok\n"))
			})

			var got bytes.Buffer

			// Act
			err := source{e}.Log(t.Context(), testRun, expect.Job{ID: 5, Name: "build"}, &got)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errBoom }

func TestSourceLogFails(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*fakeGitHub)
		w       io.Writer
		wantErr error
	}{
		{
			name:  "the server fails",
			setup: func(f *fakeGitHub) { f.on("GET", "/actions/jobs/5/logs", http.StatusInternalServerError, failure) },
			w:     &bytes.Buffer{},
		},
		{
			name: "the write fails",
			setup: func(f *fakeGitHub) {
				f.handle("GET", "/actions/jobs/5/logs", func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, "https://logs.github.test/5", http.StatusFound)
				})
				f.mux.HandleFunc("GET logs.github.test/5", func(w http.ResponseWriter, _ *http.Request) {
					_, _ = w.Write([]byte("built ok\n"))
				})
			},
			w:       failingWriter{},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newWorkflowEngine(t)
			tt.setup(f)

			// Act
			err := source{e}.Log(t.Context(), testRun, expect.Job{ID: 5, Name: "build"}, tt.w)

			// Assert
			assert.ErrorContains(t, err, "github: log of job build")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

// logStorageDown fails the requests to the log storage and serves the API.
type logStorageDown struct{ api http.RoundTripper }

func (d logStorageDown) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "logs.github.test" {
		return nil, errBoom
	}
	return d.api.RoundTrip(r)
}

func TestSourceLogKeepsTheSignedURLOutOfTheError(t *testing.T) {
	// Arrange
	e, f := newWorkflowEngine(t)
	f.handle("GET", "/actions/jobs/5/logs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://logs.github.test/5?urlSignature=SIGNATURE", http.StatusFound)
	})
	c, err := gh.NewClient(gh.WithHTTPClient(&http.Client{Transport: logStorageDown{inProcess{f.mux}}}), gh.WithURLs(new("https://github.test/"), nil))
	require.NoError(t, err)
	e.client = c

	// Act
	err = source{e}.Log(t.Context(), testRun, expect.Job{ID: 5, Name: "build"}, io.Discard)

	// Assert
	require.ErrorIs(t, err, errBoom)
	assert.ErrorContains(t, err, "github: log of job build")
	assert.NotContains(t, err.Error(), "SIGNATURE")
}

func TestEngineJobsShouldBeRejectsAStage(t *testing.T) {
	// Arrange
	// No route is set: the table fails before reading GitHub.
	e, _ := newWorkflowEngine(t)

	// Act
	err := e.JobsShouldBe(t.Context(), []service.JobRow{{Name: "build", Stage: "test"}})

	// Assert
	require.ErrorIs(t, err, errUnsupported)
	assert.ErrorContains(t, err, "no stage")
}

func TestEngineWorkflowStatusShouldBe(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		e, f := newWorkflowEngine(t)
		f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})

		// Act
		err := e.WorkflowStatusShouldBe(ctx, "SUCCEEDED")

		// Assert
		require.NoError(t, err)
	})
}

func TestSourceFailsToRead(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		read    func(*testing.T, source) error
		wantMsg string
	}{
		{
			name:    "the run",
			path:    "/actions/runs/901",
			read:    func(t *testing.T, s source) error { _, err := s.Run(t.Context(), testRun); return err },
			wantMsg: "github: run 901",
		},
		{
			name:    "the jobs",
			path:    "/actions/runs/901/jobs",
			read:    func(t *testing.T, s source) error { _, err := s.Jobs(t.Context(), testRun, false); return err },
			wantMsg: "github: jobs of run 901",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newWorkflowEngine(t)
			f.on("GET", tt.path, http.StatusInternalServerError, map[string]any{"message": "Server Error"})

			// Act
			err := tt.read(t, source{e})

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestEngineRequire(t *testing.T) {
	// Arrange
	e, _ := newEngine(t)

	// Act
	err := e.Require()

	// Assert
	require.ErrorIs(t, err, lifecycle.ErrNoWorkflow)
}
