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
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

func minutesAfterStart(minutes int) time.Time {
	return time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
}

func stamp(minutes int) *gh.Timestamp {
	return &gh.Timestamp{Time: minutesAfterStart(minutes)}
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
			got := runSource{}.matchesRef(ref, name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToJob(t *testing.T) {
	started, finished := minutesAfterStart(0), minutesAfterStart(3)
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
			got := runSource{}.toJob(job)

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
			got := runSource{}.toRun(r)

			// Assert
			require.ErrorIs(t, got.StatusErr, tt.wantErr)
			got.StatusErr = nil
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunSourceJobsReadsEveryPage(t *testing.T) {
	// Arrange
	e, f := newWorkflowEngine(t)
	f.respond("GET", "/actions/runs/901/jobs", func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, "latest", r.URL.Query().Get("filter"))
		if r.URL.Query().Get("page") == "2" {
			return jsonResponse(http.StatusOK, map[string]any{"jobs": []map[string]any{{"name": "b", "status": "queued"}}})(r)
		}
		link := http.Header{"Link": {`<https://github.test` + repoPath + `/actions/runs/901/jobs?page=2>; rel="next"`}}
		return jsonResponseWith(link, http.StatusOK, map[string]any{"jobs": []map[string]any{{"name": "a", "status": "queued"}}})(r)
	})

	// Act
	jobs, err := runSource{e}.Jobs(t.Context(), testRun, true)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []expect.Job{{Name: "a", Status: service.StatusPending}, {Name: "b", Status: service.StatusPending}}, jobs)
}

func TestRunSourceLog(t *testing.T) {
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
			f.respond("GET", "/actions/jobs/5/logs", func(r *http.Request) (*http.Response, error) {
				if tt.status == http.StatusFound {
					return redirectTo(http.StatusFound, "https://logs.github.test/5")(r)
				}
				return jsonResponse(tt.status, notFound)(r)
			})
			f.rt.On("RoundTrip", request("GET", "logs.github.test/5")).Return(response(http.StatusOK, nil, "built ok\n"))

			var got bytes.Buffer

			// Act
			err := runSource{e}.Log(t.Context(), testRun, expect.Job{ID: 5, Name: "build"}, &got)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

func TestRunSourceLogFails(t *testing.T) {
	failing := &builtinmock.MockBasedWriter{}
	failing.On("Write", mock.Anything).Return(0, errBoom)
	tests := []struct {
		name    string
		setup   func(*mockedGitHub)
		w       io.Writer
		wantErr error
	}{
		{
			name:  "the server fails",
			setup: func(f *mockedGitHub) { f.on("GET", "/actions/jobs/5/logs", http.StatusInternalServerError, failure) },
			w:     &bytes.Buffer{},
		},
		{
			name: "the write fails",
			setup: func(f *mockedGitHub) {
				f.respond("GET", "/actions/jobs/5/logs", redirectTo(http.StatusFound, "https://logs.github.test/5"))
				f.rt.On("RoundTrip", request("GET", "logs.github.test/5")).Return(response(http.StatusOK, nil, "built ok\n"))
			},
			w:       failing,
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newWorkflowEngine(t)
			tt.setup(f)

			// Act
			err := runSource{e}.Log(t.Context(), testRun, expect.Job{ID: 5, Name: "build"}, tt.w)

			// Assert
			assert.ErrorContains(t, err, "github: log of job build")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

func TestRunSourceLogKeepsTheSignedURLOutOfTheError(t *testing.T) {
	// Arrange
	e, f := newWorkflowEngine(t)
	f.respond("GET", "/actions/jobs/5/logs", redirectTo(http.StatusFound, "https://logs.github.test/5?urlSignature=SIGNATURE"))
	f.rt.On("RoundTrip", request("GET", "logs.github.test/5")).Return(transportError(errBoom))

	// Act
	err := runSource{e}.Log(t.Context(), testRun, expect.Job{ID: 5, Name: "build"}, io.Discard)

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

func TestRunSourceFailsToRead(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		read    func(*testing.T, runSource) error
		wantMsg string
	}{
		{
			name:    "the run",
			path:    "/actions/runs/901",
			read:    func(t *testing.T, s runSource) error { _, err := s.Run(t.Context(), testRun); return err },
			wantMsg: "github: run 901",
		},
		{
			name:    "the jobs",
			path:    "/actions/runs/901/jobs",
			read:    func(t *testing.T, s runSource) error { _, err := s.Jobs(t.Context(), testRun, false); return err },
			wantMsg: "github: jobs of run 901",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newWorkflowEngine(t)
			f.on("GET", tt.path, http.StatusInternalServerError, map[string]any{"message": "Server Error"})

			// Act
			err := tt.read(t, runSource{e})

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestEngineRequire(t *testing.T) {
	// Arrange
	e, _ := newEngine(t)

	// Act
	err := e.RequireRun()

	// Assert
	require.ErrorIs(t, err, lifecycle.ErrNoWorkflow)
}
