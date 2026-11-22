package github

import (
	"context"
	"net/http"
	"testing"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/expect"
	"github.com/delfimarime/hecate/cli/internal/integration/provider/runs"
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
	}
	for _, tt := range tests {
		t.Run(tt.ref+"/"+tt.name, func(t *testing.T) {
			// Arrange
			ref, name := tt.ref, tt.name

			// Act
			got := matchesRef(ref, name)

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
			want: expect.Job{ID: 5, Name: "build", Status: provider.StatusSucceeded, StartedAt: &started, FinishedAt: &finished, Duration: 3 * time.Minute},
		},
		{
			name: "a queued job drops GitHub's start stamp",
			job:  &gh.WorkflowJob{Name: new("test"), Status: new("queued"), StartedAt: stamp(0)},
			want: expect.Job{Name: "test", Status: provider.StatusPending},
		},
		{
			name: "a waiting job starts MANUAL",
			job:  &gh.WorkflowJob{Name: new("deploy"), Status: new("waiting"), StartedAt: stamp(0)},
			want: expect.Job{Name: "deploy", Status: provider.StatusWaiting, Start: provider.StartManual},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			job := tt.job

			// Act
			got := toJob(job)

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
		{name: "a running run", run: &gh.WorkflowRun{Status: new("in_progress"), RunStartedAt: stamp(0), UpdatedAt: stamp(2)}, want: expect.Run{Status: provider.StatusRunning}},
		{
			name: "a completed run",
			run:  &gh.WorkflowRun{Status: new("completed"), Conclusion: new("failure"), RunStartedAt: stamp(1), UpdatedAt: stamp(6)},
			want: expect.Run{Status: provider.StatusFailed, Duration: 5 * time.Minute},
		},
		{name: "a neutral run", run: &gh.WorkflowRun{Status: new("completed"), Conclusion: new("neutral")}, wantErr: ErrNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := tt.run

			// Act
			got := toRun(r)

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
	assert.Equal(t, []expect.Job{{Name: "a", Status: provider.StatusPending}, {Name: "b", Status: provider.StatusPending}}, jobs)
}

func TestSourceLog(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		want    string
		wantErr bool
	}{
		{name: "a finished job's log", status: http.StatusFound, want: "built ok\n"},
		{name: "no log yet", status: http.StatusNotFound},
		{name: "GitHub fails", status: http.StatusInternalServerError, wantErr: true},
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

			// Act
			got, err := source{e}.Log(t.Context(), testRun, expect.Job{ID: 5, Name: "build"})

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEngineJobsShouldBeRejectsAStage(t *testing.T) {
	// Arrange
	// No route is set: the table fails before reading GitHub.
	e, _ := newWorkflowEngine(t)

	// Act
	err := e.JobsShouldBe(t.Context(), []provider.JobRow{{Name: "build", Stage: "test"}})

	// Assert
	require.ErrorIs(t, err, ErrUnsupported)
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
		wantErr string
	}{
		{
			name:    "the run",
			path:    "/actions/runs/901",
			read:    func(t *testing.T, s source) error { _, err := s.Run(t.Context(), testRun); return err },
			wantErr: "github: run 901",
		},
		{
			name:    "the jobs",
			path:    "/actions/runs/901/jobs",
			read:    func(t *testing.T, s source) error { _, err := s.Jobs(t.Context(), testRun, false); return err },
			wantErr: "github: jobs of run 901",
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
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestEngineRequire(t *testing.T) {
	// Arrange
	e, _ := newEngine(t)

	// Act
	err := e.Require()

	// Assert
	require.ErrorIs(t, err, runs.ErrNoWorkflow)
}
