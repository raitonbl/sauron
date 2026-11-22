package expect

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// at returns a time some minutes after a fixed start, for job start and finish times.
func at(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

func TestCheckJobRow(t *testing.T) {
	lint := Job{Name: "lint", Stage: "check", Status: service.StatusSucceeded, StartedAt: at(0), FinishedAt: at(2)}
	lintRunning := Job{Name: "lint", Stage: "check", Status: service.StatusRunning, StartedAt: at(0)}
	tests := []struct {
		name        string
		row         service.JobRow
		jobs        []Job
		wantPending string
		wantErr     error
	}{
		{name: "no such job yet", row: service.JobRow{Name: "build"}, jobs: []Job{lint}, wantPending: `no job "build" yet`},
		{name: "a name alone holds once the job exists", row: service.JobRow{Name: "lint"}, jobs: []Job{lint}},
		{name: "the stage differs", row: service.JobRow{Name: "lint", Stage: "test"}, jobs: []Job{lint}, wantErr: ErrNotMet},
		{name: "the start is not known yet", row: service.JobRow{Name: "lint", Start: service.StartAuto}, jobs: []Job{lint}, wantPending: `the start of job "lint" is not known yet`},
		{name: "the start differs", row: service.JobRow{Name: "lint", Start: service.StartManual}, jobs: []Job{{Name: "lint", Start: service.StartAuto}}, wantErr: ErrNotMet},
		{name: "the status is still coming", row: service.JobRow{Name: "lint", Status: service.StatusSucceeded}, jobs: []Job{lintRunning}, wantPending: `job "lint" is RUNNING`},
		{name: "another final status", row: service.JobRow{Name: "lint", Status: service.StatusFailed}, jobs: []Job{lint}, wantErr: service.ErrUnexpectedStatus},
		{
			name: "runs after, started once the other completed",
			row:  service.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs: []Job{lint, {Name: "test", Status: service.StatusRunning, StartedAt: at(2)}},
		},
		{
			name:    "runs after, started before the other completed",
			row:     service.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs:    []Job{lint, {Name: "test", Status: service.StatusRunning, StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:    "runs after, started while the other still runs",
			row:     service.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs:    []Job{lintRunning, {Name: "test", Status: service.StatusRunning, StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:        "runs after, not started and the other still runs",
			row:         service.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs:        []Job{lintRunning, {Name: "test", Status: service.StatusPending}},
			wantPending: `job "lint" is RUNNING`,
		},
		{
			name: "runs after, not started and the other completed",
			row:  service.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs: []Job{lint, {Name: "test", Status: service.StatusPending}},
		},
		{
			name: "runs after a matrix job, every member",
			row:  service.JobRow{Name: "deploy", RunsAfter: []string{"test"}},
			jobs: []Job{
				{Name: "test: [a]", Status: service.StatusSucceeded, FinishedAt: at(3)},
				{Name: "test: [b]", Status: service.StatusSucceeded, FinishedAt: at(5)},
				{Name: "deploy", Status: service.StatusRunning, StartedAt: at(4)},
			},
			wantErr: ErrNotMet,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			row := tt.row

			// Act
			pending, err := checkJobRow(row, tt.jobs, member)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPending, pending)
		})
	}
}

func TestCheckJobRows(t *testing.T) {
	jobs := []Job{{Name: "lint", Stage: "check", Status: service.StatusSucceeded}, {Name: "build", Status: service.StatusFailed}}
	tests := []struct {
		name         string
		rows         []service.JobRow
		exactly      bool
		wantDone     bool
		wantErrs     []error
		wantMessages []string
	}{
		{name: "every row holds", rows: []service.JobRow{{Name: "lint"}}, wantDone: true},
		{name: "an unlisted job, exactly", rows: []service.JobRow{{Name: "lint"}}, exactly: true, wantErrs: []error{ErrNotMet}, wantMessages: []string{"job build is not in the table"}},
		{
			name:         "every failed row is named",
			rows:         []service.JobRow{{Name: "lint", Stage: "test"}, {Name: "build", Status: service.StatusSucceeded}},
			wantErrs:     []error{ErrNotMet, service.ErrUnexpectedStatus},
			wantMessages: []string{"job lint:", "job build:"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rows := tt.rows

			// Act
			_, done, err := checkJobRows(rows, jobs, member, tt.exactly)

			// Assert
			assert.Equal(t, tt.wantDone, done)
			for _, want := range tt.wantErrs {
				require.ErrorIs(t, err, want)
			}
			for _, want := range tt.wantMessages {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}
