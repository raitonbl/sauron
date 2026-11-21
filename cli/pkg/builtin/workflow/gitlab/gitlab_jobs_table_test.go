package gitlab

import (
	"context"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// at returns a time some minutes after a fixed start, for job start and finish times.
func at(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

func TestGitlabAPIJobsShouldBe(t *testing.T) {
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
				api, tc := newWorkflowAPI(t)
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

func TestGitlabAPIJobsShouldBeRejectsATable(t *testing.T) {
	tests := []struct {
		name    string
		table   *godog.Table
		wantErr error
	}{
		{"no table", nil, table.ErrInvalid},
		{"an unknown start mode", gherkinTable([]string{"name", "start"}, []string{"deploy", "LATER"}), workflow.ErrUnknownStartMode},
		{"an unknown status", gherkinTable([]string{"name", "status"}, []string{"deploy", "DONE"}), workflow.ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the sentence must fail before calling GitLab.
			api, _ := newWorkflowAPI(t)

			// Act
			err := api.JobsShouldBe(t.Context(), tt.table)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestCheckJobRow(t *testing.T) {
	lint := &gl.Job{Name: "lint", Stage: "check", Status: "success", StartedAt: at(0), FinishedAt: at(2)}
	lintRunning := &gl.Job{Name: "lint", Stage: "check", Status: "running", StartedAt: at(0)}
	tests := []struct {
		name        string
		row         jobRow
		jobs        []*gl.Job
		wantPending string
		wantErr     error
	}{
		{name: "no such job yet", row: jobRow{name: "build"}, jobs: []*gl.Job{lint}, wantPending: `no job "build" yet`},
		{name: "a name alone holds once the job exists", row: jobRow{name: "lint"}, jobs: []*gl.Job{lint}},
		{name: "the stage differs", row: jobRow{name: "lint", stage: "test"}, jobs: []*gl.Job{lint}, wantErr: ErrNotMet},
		{name: "the status is still coming", row: jobRow{name: "lint", status: workflow.StatusSucceeded}, jobs: []*gl.Job{lintRunning}, wantPending: `job "lint" is RUNNING`},
		{name: "another final status", row: jobRow{name: "lint", status: workflow.StatusFailed}, jobs: []*gl.Job{lint}, wantErr: workflow.ErrUnexpectedStatus},
		{
			name: "runs after, started once the other completed",
			row:  jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs: []*gl.Job{lint, {Name: "test", Status: "running", StartedAt: at(2)}},
		},
		{
			name:    "runs after, started before the other completed",
			row:     jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs:    []*gl.Job{lint, {Name: "test", Status: "running", StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:    "runs after, started while the other still runs",
			row:     jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs:    []*gl.Job{lintRunning, {Name: "test", Status: "running", StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:        "runs after, not started and the other still runs",
			row:         jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs:        []*gl.Job{lintRunning, {Name: "test", Status: "created"}},
			wantPending: `job "lint" is RUNNING`,
		},
		{
			name: "runs after, not started and the other completed",
			row:  jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs: []*gl.Job{lint, {Name: "test", Status: "created"}},
		},
		{
			name: "runs after a matrix job, every member",
			row:  jobRow{name: "deploy", runsAfter: []string{"test"}},
			jobs: []*gl.Job{
				{Name: "test: [a]", Status: "success", FinishedAt: at(3)},
				{Name: "test: [b]", Status: "success", FinishedAt: at(5)},
				{Name: "deploy", Status: "running", StartedAt: at(4)},
			},
			wantErr: ErrNotMet,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			v := jobsView{jobs: tt.jobs}

			// Act
			pending, err := checkJobRow(tt.row, v)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPending, pending)
		})
	}
}

func TestCheckJobRowsReportsEveryFailedRow(t *testing.T) {
	// Arrange
	rows := []jobRow{{name: "lint", stage: "test"}, {name: "build", status: workflow.StatusSucceeded}}
	v := jobsView{jobs: []*gl.Job{{Name: "lint", Stage: "check"}, {Name: "build", Status: "failed"}}}

	// Act
	_, done, err := checkJobRows(rows, v, false)

	// Assert
	assert.False(t, done)
	require.ErrorIs(t, err, ErrNotMet)
	require.ErrorIs(t, err, workflow.ErrUnexpectedStatus)
	assert.ErrorContains(t, err, "job lint:")
	assert.ErrorContains(t, err, "job build:")
}
