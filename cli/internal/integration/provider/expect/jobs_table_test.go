package expect

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

// at returns a time some minutes after a fixed start, for job start and finish times.
func at(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

func TestCheckJobRow(t *testing.T) {
	lint := Job{Name: "lint", Stage: "check", Status: provider.StatusSucceeded, StartedAt: at(0), FinishedAt: at(2)}
	lintRunning := Job{Name: "lint", Stage: "check", Status: provider.StatusRunning, StartedAt: at(0)}
	tests := []struct {
		name        string
		row         provider.JobRow
		jobs        []Job
		wantPending string
		wantErr     error
	}{
		{name: "no such job yet", row: provider.JobRow{Name: "build"}, jobs: []Job{lint}, wantPending: `no job "build" yet`},
		{name: "a name alone holds once the job exists", row: provider.JobRow{Name: "lint"}, jobs: []Job{lint}},
		{name: "the stage differs", row: provider.JobRow{Name: "lint", Stage: "test"}, jobs: []Job{lint}, wantErr: ErrNotMet},
		{name: "the start is not known yet", row: provider.JobRow{Name: "lint", Start: provider.StartAuto}, jobs: []Job{lint}, wantPending: `the start of job "lint" is not known yet`},
		{name: "the start differs", row: provider.JobRow{Name: "lint", Start: provider.StartManual}, jobs: []Job{{Name: "lint", Start: provider.StartAuto}}, wantErr: ErrNotMet},
		{name: "the status is still coming", row: provider.JobRow{Name: "lint", Status: provider.StatusSucceeded}, jobs: []Job{lintRunning}, wantPending: `job "lint" is RUNNING`},
		{name: "another final status", row: provider.JobRow{Name: "lint", Status: provider.StatusFailed}, jobs: []Job{lint}, wantErr: provider.ErrUnexpectedStatus},
		{
			name: "runs after, started once the other completed",
			row:  provider.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs: []Job{lint, {Name: "test", Status: provider.StatusRunning, StartedAt: at(2)}},
		},
		{
			name:    "runs after, started before the other completed",
			row:     provider.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs:    []Job{lint, {Name: "test", Status: provider.StatusRunning, StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:    "runs after, started while the other still runs",
			row:     provider.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs:    []Job{lintRunning, {Name: "test", Status: provider.StatusRunning, StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:        "runs after, not started and the other still runs",
			row:         provider.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs:        []Job{lintRunning, {Name: "test", Status: provider.StatusPending}},
			wantPending: `job "lint" is RUNNING`,
		},
		{
			name: "runs after, not started and the other completed",
			row:  provider.JobRow{Name: "test", RunsAfter: []string{"lint"}},
			jobs: []Job{lint, {Name: "test", Status: provider.StatusPending}},
		},
		{
			name: "runs after a matrix job, every member",
			row:  provider.JobRow{Name: "deploy", RunsAfter: []string{"test"}},
			jobs: []Job{
				{Name: "test: [a]", Status: provider.StatusSucceeded, FinishedAt: at(3)},
				{Name: "test: [b]", Status: provider.StatusSucceeded, FinishedAt: at(5)},
				{Name: "deploy", Status: provider.StatusRunning, StartedAt: at(4)},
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
	jobs := []Job{{Name: "lint", Stage: "check", Status: provider.StatusSucceeded}, {Name: "build", Status: provider.StatusFailed}}
	tests := []struct {
		name         string
		rows         []provider.JobRow
		exactly      bool
		wantDone     bool
		wantErrs     []error
		wantMessages []string
	}{
		{name: "every row holds", rows: []provider.JobRow{{Name: "lint"}}, wantDone: true},
		{name: "an unlisted job, exactly", rows: []provider.JobRow{{Name: "lint"}}, exactly: true, wantErrs: []error{ErrNotMet}, wantMessages: []string{"job build is not in the table"}},
		{
			name:         "every failed row is named",
			rows:         []provider.JobRow{{Name: "lint", Stage: "test"}, {Name: "build", Status: provider.StatusSucceeded}},
			wantErrs:     []error{ErrNotMet, provider.ErrUnexpectedStatus},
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
