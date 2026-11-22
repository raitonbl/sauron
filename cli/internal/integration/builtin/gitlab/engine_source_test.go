package gitlab

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/cli/internal/kit/watch"
	"github.com/delfimarime/hecate/cli/internal/workflow"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// at returns a time some minutes after a fixed start, for job start and finish times.
func at(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

func TestEngineJobsShouldBe(t *testing.T) {
	header := []string{"name", "runs after", "stage", "start", "status"}
	running := []*gl.Job{
		{Name: "lint", Stage: "check", Status: "success", StartedAt: at(0), FinishedAt: at(2)},
		{Name: "unit-test", Stage: "test", Status: "running", StartedAt: at(3)},
		{Name: "deploy", Stage: "deploy", Status: "created"},
	}
	waiting := []*gl.Job{
		running[0],
		{Name: "unit-test", Stage: "test", Status: "success", StartedAt: at(3), FinishedAt: at(9)},
		{Name: "deploy", Stage: "deploy", Status: "manual"},
	}
	tests := []struct {
		name        string
		exactly     bool
		rows        [][]string
		polls       [][]*gl.Job
		wantErr     error
		wantMessage string
	}{
		{
			name: "the jobs reach the table",
			rows: [][]string{
				{"unit-test", "lint", "test", "AUTO", "SUCCEEDED"},
				{"deploy", "unit-test", "deploy", "MANUAL", "WAITING"},
			},
			polls: [][]*gl.Job{running, waiting},
		},
		{
			name:    "exactly, every job listed",
			exactly: true,
			rows:    [][]string{{"lint", "", "", "", ""}, {"unit-test", "", "", "", ""}, {"deploy", "", "", "", ""}},
			polls:   [][]*gl.Job{waiting},
		},
		{
			name:        "exactly, a job is not listed",
			exactly:     true,
			rows:        [][]string{{"unit-test", "", "", "", ""}, {"deploy", "", "", "", ""}},
			polls:       [][]*gl.Job{waiting},
			wantErr:     ErrNotMet,
			wantMessage: "job lint is not in the table",
		},
		{
			name:        "the start mode differs",
			rows:        [][]string{{"deploy", "", "", "AUTO", ""}},
			polls:       [][]*gl.Job{waiting},
			wantErr:     ErrNotMet,
			wantMessage: "deploy starts MANUAL, expected AUTO",
		},
		{
			name:    "the timeout passes",
			rows:    [][]string{{"unit-test", "", "", "", "SUCCEEDED"}},
			polls:   [][]*gl.Job{running},
			wantErr: watch.ErrExpired,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				expectPipeline(tc, &gl.Pipeline{ID: testPipeline, IID: 12, Status: "running"})
				expectManualJobs(tc, `{"data":{"project":{"pipeline":{"jobs":{"nodes":[`+
					`{"name":"lint","manualJob":false},{"name":"unit-test","manualJob":false},{"name":"deploy","manualJob":true}]}}}}}`, nil)
				sentence := api.JobsShouldBe
				if tt.exactly {
					sentence = api.JobsShouldBeExactly
				}

				// Act
				err := sentence(ctx, gherkinTable(append([][]string{header}, tt.rows...)...))

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantMessage != "" {
					assert.ErrorContains(t, err, tt.wantMessage)
				}
			})
		})
	}
}

func TestEngineJobsShouldBeRejectsATable(t *testing.T) {
	tests := []struct {
		name    string
		table   notation.Table
		wantErr error
	}{
		{"no table", notation.Table{}, table.ErrInvalid},
		{"an unknown start mode", gherkinTable([]string{"name", "start"}, []string{"deploy", "LATER"}), workflow.ErrUnknownStartMode},
		{"an unknown status", gherkinTable([]string{"name", "status"}, []string{"deploy", "DONE"}), workflow.ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the sentence must fail before calling GitLab.
			api, _ := newWorkflowEngine(t)

			// Act
			err := api.JobsShouldBe(t.Context(), tt.table)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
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
			job:  &gl.Job{ID: 3, Name: "lint", Stage: "check", Status: "success", StartedAt: at(0), FinishedAt: at(2), Duration: 90.5},
			want: expect.Job{ID: 3, Name: "lint", Stage: "check", Status: workflow.StatusSucceeded, StartedAt: at(0), FinishedAt: at(2), Duration: 90500 * time.Millisecond},
		},
		{name: "a manual job", job: &gl.Job{Name: "deploy", Status: "manual"}, manual: map[string]bool{"deploy": true}, want: expect.Job{Name: "deploy", Status: workflow.StatusWaiting, Start: workflow.StartManual}},
		{name: "an automatic job", job: &gl.Job{Name: "lint", Status: "running"}, manual: map[string]bool{"lint": false}, want: expect.Job{Name: "lint", Status: workflow.StatusRunning, Start: workflow.StartAuto}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			job := tt.job

			// Act
			got := toJob(job, tt.manual)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToJobKeepsAStatusWithNoEquivalent(t *testing.T) {
	// Arrange
	job := &gl.Job{Name: "hook", Status: "waiting_for_callback"}

	// Act
	got := toJob(job, nil)

	// Assert
	require.ErrorIs(t, got.StatusErr, ErrNoEquivalentStatus)
	assert.Empty(t, got.Start, "the start is not read")
}

func TestSourceTriggerFailsToPlay(t *testing.T) {
	// Arrange
	api, tc := newWorkflowEngine(t)
	tc.MockJobs.EXPECT().PlayJob(testProject.ID, int64(5), gomock.Any(), gomock.Any()).Return(nil, &gl.Response{}, errors.New("403 Forbidden"))

	// Act
	err := source{api}.Trigger(t.Context(), []expect.Job{{ID: 5, Name: "deploy"}}, nil)

	// Assert
	require.ErrorContains(t, err, "gitlab: play job deploy: 403 Forbidden")
}
