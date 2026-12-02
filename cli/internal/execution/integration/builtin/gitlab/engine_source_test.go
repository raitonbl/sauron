package gitlab

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

func minutesAfterStart(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

func TestRunSourceRun(t *testing.T) {
	tests := []struct {
		name     string
		pipeline *gl.Pipeline
		want     expect.Run
		wantErr  error
	}{
		{name: "a running pipeline", pipeline: &gl.Pipeline{Status: "running"}, want: expect.Run{Status: service.StatusRunning}},
		{name: "a finished pipeline", pipeline: &gl.Pipeline{Status: "success", Duration: 300}, want: expect.Run{Status: service.StatusSucceeded, Duration: 5 * time.Minute}},
		{name: "a status with no equivalent", pipeline: &gl.Pipeline{Status: "waiting_for_callback"}, wantErr: errNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newWorkflowEngine(t)
			expectPipeline(tc, tt.pipeline)

			// Act
			got, err := runSource{api}.Run(t.Context(), testPipeline)

			// Assert
			require.NoError(t, err)
			require.ErrorIs(t, got.StatusErr, tt.wantErr)
			got.StatusErr = nil
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToJob(t *testing.T) {
	tests := []struct {
		name   string
		job    *gl.Job
		manual map[string]bool
		want   expect.Job
	}{
		{
			name: "a job in the model",
			job:  &gl.Job{ID: 3, Name: "lint", Stage: "check", Status: "success", StartedAt: minutesAfterStart(0), FinishedAt: minutesAfterStart(2), Duration: 90.5},
			want: expect.Job{ID: 3, Name: "lint", Stage: "check", Status: service.StatusSucceeded, StartedAt: minutesAfterStart(0), FinishedAt: minutesAfterStart(2), Duration: 90500 * time.Millisecond},
		},
		{name: "a manual job", job: &gl.Job{Name: "deploy", Status: "manual"}, manual: map[string]bool{"deploy": true}, want: expect.Job{Name: "deploy", Status: service.StatusWaiting, Start: service.StartManual}},
		{name: "an automatic job", job: &gl.Job{Name: "lint", Status: "running"}, manual: map[string]bool{"lint": false}, want: expect.Job{Name: "lint", Status: service.StatusRunning, Start: service.StartAuto}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			job := tt.job

			// Act
			got := runSource{}.toJob(job, tt.manual)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToJobKeepsAStatusWithNoEquivalent(t *testing.T) {
	// Arrange
	job := &gl.Job{Name: "hook", Status: "waiting_for_callback"}

	// Act
	got := runSource{}.toJob(job, nil)

	// Assert
	require.ErrorIs(t, got.StatusErr, errNoEquivalentStatus)
	assert.Empty(t, got.Start, "the start is not read")
}

func TestRunSourceLog(t *testing.T) {
	// Arrange
	api, tc := newWorkflowEngine(t)
	tc.rt.On("RoundTrip", request(http.MethodGet, "/api/v4/projects/7/jobs/1/trace")).Return(response(http.StatusOK, nil, "built ok\n"))
	var got bytes.Buffer

	// Act
	err := runSource{api}.Log(t.Context(), testPipeline, expect.Job{ID: 1, Name: "build"}, &got)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "built ok\n", got.String())
}

func TestRunSourceLogFails(t *testing.T) {
	failing := &builtinmock.MockBasedWriter{}
	failing.On("Write", mock.Anything).Return(0, errBoom)
	tests := []struct {
		name    string
		status  int
		w       io.Writer
		wantErr error
	}{
		{name: "the server fails", status: http.StatusNotFound, w: &bytes.Buffer{}, wantErr: gl.ErrNotFound},
		{name: "the write fails", status: http.StatusOK, w: failing, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newWorkflowEngine(t)
			tc.rt.On("RoundTrip", request(http.MethodGet, "/api/v4/projects/7/jobs/1/trace")).Return(response(tt.status, nil, "built ok\n"))

			// Act
			err := runSource{api}.Log(t.Context(), testPipeline, expect.Job{ID: 1, Name: "build"}, tt.w)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, "gitlab: log of job build")
		})
	}
}

func TestRunSourceFailsToRead(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*mockedGitLab)
		read    func(context.Context, runSource) error
		wantMsg string
	}{
		{
			name:    "the run",
			setup:   failPipeline,
			read:    func(ctx context.Context, s runSource) error { _, err := s.Run(ctx, testPipeline); return err },
			wantMsg: "gitlab: pipeline 901",
		},
		{
			name: "the jobs",
			setup: func(tc *mockedGitLab) {
				tc.jobs.On("ListPipelineJobs", testProject.ID, testPipeline, mock.Anything, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
			},
			read:    func(ctx context.Context, s runSource) error { _, err := s.Jobs(ctx, testPipeline, false); return err },
			wantMsg: "gitlab: jobs of pipeline 901",
		},
		{
			name: "the pipeline read for the jobs start",
			setup: func(tc *mockedGitLab) {
				expectJobs(tc, []*gl.Job{{ID: 1, Name: "build"}})
				failPipeline(tc)
			},
			read:    func(ctx context.Context, s runSource) error { _, err := s.Jobs(ctx, testPipeline, true); return err },
			wantMsg: "gitlab: pipeline 901",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newWorkflowEngine(t)
			tt.setup(tc)

			// Act
			err := tt.read(t.Context(), runSource{api})

			// Assert
			require.ErrorIs(t, err, errBoom)
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func failPipeline(tc *mockedGitLab) {
	tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
}

func TestRunSourceTriggerFailsToPlay(t *testing.T) {
	// Arrange
	api, tc := newWorkflowEngine(t)
	tc.jobs.On("PlayJob", testProject.ID, int64(5), mock.Anything, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()

	// Act
	err := runSource{api}.Trigger(t.Context(), testPipeline, []expect.Job{{ID: 5, Name: "deploy"}}, nil)

	// Assert
	require.ErrorIs(t, err, errBoom)
	assert.ErrorContains(t, err, "gitlab: play job deploy")
}

func TestEngineWorkflowStatusShouldBe(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
		// Arrange
		api, tc := newWorkflowEngine(t)
		expectPipeline(tc, &gl.Pipeline{Status: "running"}, &gl.Pipeline{Status: "success"})

		// Act
		err := api.WorkflowStatusShouldBe(ctx, service.StatusSucceeded)

		// Assert
		require.NoError(t, err)
	})
}

func TestEngineWorkflowStatusShouldBeRejectsNoWorkflow(t *testing.T) {
	// Arrange
	// No expectations are set: the sentence must fail before calling GitLab.
	api, _ := newEngine(t)

	// Act
	err := api.WorkflowStatusShouldBe(t.Context(), service.StatusSucceeded)

	// Assert
	require.ErrorIs(t, err, lifecycle.ErrNoWorkflow)
}

func TestEngineJobStatusShouldBe(t *testing.T) {
	member := func(values, status string) *gl.Job {
		return &gl.Job{Name: "test: [" + values + "]", Status: status}
	}
	tests := []struct {
		name    string
		job     string
		polls   [][]*gl.Job
		wantErr error
	}{
		{name: "every matrix member reaches it", job: "test", polls: [][]*gl.Job{{member("a", "success"), member("b", "running")}, {member("a", "success"), member("b", "success")}}},
		{name: "one matrix member is enough", job: "test[b]", polls: [][]*gl.Job{{member("a", "failed"), member("b", "success")}}},
		{name: "a manual job never triggered", job: "build", polls: [][]*gl.Job{{{Name: "build", Status: "manual"}}}, wantErr: service.ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)

				// Act
				err := api.JobStatusShouldBe(ctx, tt.job, service.StatusSucceeded)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestEngineJobsShouldBe(t *testing.T) {
	running := []*gl.Job{
		{Name: "lint", Stage: "check", Status: "success", StartedAt: minutesAfterStart(0), FinishedAt: minutesAfterStart(2)},
		{Name: "unit-test", Stage: "test", Status: "running", StartedAt: minutesAfterStart(3)},
		{Name: "deploy", Stage: "deploy", Status: "created"},
	}
	waiting := []*gl.Job{
		running[0],
		{Name: "unit-test", Stage: "test", Status: "success", StartedAt: minutesAfterStart(3), FinishedAt: minutesAfterStart(9)},
		{Name: "deploy", Stage: "deploy", Status: "manual"},
	}
	tests := []struct {
		name    string
		rows    []service.JobRow
		polls   [][]*gl.Job
		wantErr error
		wantMsg string
	}{
		{
			name: "the jobs reach the table",
			rows: []service.JobRow{
				{Name: "unit-test", RunsAfter: []string{"lint"}, Stage: "test", Start: service.StartAuto, Status: service.StatusSucceeded},
				{Name: "deploy", RunsAfter: []string{"unit-test"}, Stage: "deploy", Start: service.StartManual, Status: service.StatusWaiting},
			},
			polls: [][]*gl.Job{running, waiting},
		},
		{
			name:    "the start mode differs",
			rows:    []service.JobRow{{Name: "deploy", Start: service.StartAuto}},
			polls:   [][]*gl.Job{waiting},
			wantErr: expect.ErrNotMet,
			wantMsg: "deploy starts MANUAL, expected AUTO",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				expectPipeline(tc, &gl.Pipeline{ID: testPipeline, IID: 12, Status: "running"})
				expectManualJobs(tc, `{"data":{"project":{"pipeline":{"jobs":{"nodes":[`+
					`{"name":"lint","manualJob":false},{"name":"unit-test","manualJob":false},{"name":"deploy","manualJob":true}]}}}}}`, nil)

				// Act
				err := api.JobsShouldBe(ctx, tt.rows)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantMsg != "" {
					assert.ErrorContains(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestMatchesRef(t *testing.T) {
	tests := []struct {
		ref, name string
		want      bool
	}{
		{"unit-test", "unit-test", true},
		{"unit-test", "unit-test: [linux, 18]", true},
		{"unit-test", "unit-test-e2e", false},
		{"unit-test", "unit", false},
		{"unit-test[linux, 18]", "unit-test: [linux, 18]", true},
		{"unit-test[linux, 18]", "unit-test: [linux, 20]", false},
		{"unit-test[linux, 18]", "unit-test", false},
		{"unit-test[linux", "unit-test: [linux, 18]", false},
	}
	for _, tt := range tests {
		t.Run(tt.ref+" names "+tt.name, func(t *testing.T) {
			// Arrange
			ref, name := tt.ref, tt.name

			// Act
			got := runSource{}.matchesRef(ref, name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEngineListJobsReadsEveryPage(t *testing.T) {
	// Arrange
	api, tc := newWorkflowEngine(t)
	build, test := &gl.Job{ID: 1, Name: "build"}, &gl.Job{ID: 2, Name: "test"}
	mock.InOrder(
		tc.jobs.On("ListPipelineJobs", testProject.ID, testPipeline, &gl.ListJobsOptions{PerPage: 100, IncludeRetried: new(false)}, mock.Anything).
			Return([]*gl.Job{build}, &gl.Response{NextPage: 2}, nil).Once(),
		tc.jobs.On("ListPipelineJobs", testProject.ID, testPipeline, mock.Anything, mock.Anything).
			Return([]*gl.Job{test}, &gl.Response{}, nil).Once(),
	)

	// Act
	got, err := api.listJobs(t.Context(), testProject, testPipeline)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []*gl.Job{build, test}, got)
}
