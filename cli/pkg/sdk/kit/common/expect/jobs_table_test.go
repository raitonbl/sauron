package expect

import (
	"testing"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// at returns a time some minutes after a fixed start, for job start and finish times.
func at(minutes int) *time.Time {
	t := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Add(time.Duration(minutes) * time.Minute)
	return &t
}

// gherkinTable builds a sentence table from its rows, the header first.
func gherkinTable(rows ...[]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		row := &messages.PickleTableRow{}
		for _, v := range r {
			row.Cells = append(row.Cells, &messages.PickleTableCell{Value: v})
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func TestReadJobRows(t *testing.T) {
	tests := []struct {
		name    string
		table   *godog.Table
		want    []jobRow
		wantErr error
	}{
		{
			name:  "every column",
			table: gherkinTable([]string{"name", "runs after", "stage", "start", "status"}, []string{"deploy", "lint, test", "ship", "MANUAL", "WAITING"}),
			want:  []jobRow{{name: "deploy", runsAfter: []string{"lint", "test"}, stage: "ship", start: workflow.StartManual, status: workflow.StatusWaiting}},
		},
		{name: "no table", wantErr: table.ErrInvalid},
		{name: "an unknown start mode", table: gherkinTable([]string{"name", "start"}, []string{"deploy", "LATER"}), wantErr: workflow.ErrUnknownStartMode},
		{name: "an unknown status", table: gherkinTable([]string{"name", "status"}, []string{"deploy", "DONE"}), wantErr: workflow.ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tbl := tt.table

			// Act
			got, err := readJobRows(tbl)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCheckJobRow(t *testing.T) {
	lint := Job{Name: "lint", Stage: "check", Status: workflow.StatusSucceeded, StartedAt: at(0), FinishedAt: at(2)}
	lintRunning := Job{Name: "lint", Stage: "check", Status: workflow.StatusRunning, StartedAt: at(0)}
	tests := []struct {
		name        string
		row         jobRow
		jobs        []Job
		wantPending string
		wantErr     error
	}{
		{name: "no such job yet", row: jobRow{name: "build"}, jobs: []Job{lint}, wantPending: `no job "build" yet`},
		{name: "a name alone holds once the job exists", row: jobRow{name: "lint"}, jobs: []Job{lint}},
		{name: "the stage differs", row: jobRow{name: "lint", stage: "test"}, jobs: []Job{lint}, wantErr: ErrNotMet},
		{name: "the start is not known yet", row: jobRow{name: "lint", start: workflow.StartAuto}, jobs: []Job{lint}, wantPending: `the start of job "lint" is not known yet`},
		{name: "the start differs", row: jobRow{name: "lint", start: workflow.StartManual}, jobs: []Job{{Name: "lint", Start: workflow.StartAuto}}, wantErr: ErrNotMet},
		{name: "the status is still coming", row: jobRow{name: "lint", status: workflow.StatusSucceeded}, jobs: []Job{lintRunning}, wantPending: `job "lint" is RUNNING`},
		{name: "another final status", row: jobRow{name: "lint", status: workflow.StatusFailed}, jobs: []Job{lint}, wantErr: workflow.ErrUnexpectedStatus},
		{
			name: "runs after, started once the other completed",
			row:  jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs: []Job{lint, {Name: "test", Status: workflow.StatusRunning, StartedAt: at(2)}},
		},
		{
			name:    "runs after, started before the other completed",
			row:     jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs:    []Job{lint, {Name: "test", Status: workflow.StatusRunning, StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:    "runs after, started while the other still runs",
			row:     jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs:    []Job{lintRunning, {Name: "test", Status: workflow.StatusRunning, StartedAt: at(1)}},
			wantErr: ErrNotMet,
		},
		{
			name:        "runs after, not started and the other still runs",
			row:         jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs:        []Job{lintRunning, {Name: "test", Status: workflow.StatusPending}},
			wantPending: `job "lint" is RUNNING`,
		},
		{
			name: "runs after, not started and the other completed",
			row:  jobRow{name: "test", runsAfter: []string{"lint"}},
			jobs: []Job{lint, {Name: "test", Status: workflow.StatusPending}},
		},
		{
			name: "runs after a matrix job, every member",
			row:  jobRow{name: "deploy", runsAfter: []string{"test"}},
			jobs: []Job{
				{Name: "test: [a]", Status: workflow.StatusSucceeded, FinishedAt: at(3)},
				{Name: "test: [b]", Status: workflow.StatusSucceeded, FinishedAt: at(5)},
				{Name: "deploy", Status: workflow.StatusRunning, StartedAt: at(4)},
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
	jobs := []Job{{Name: "lint", Stage: "check", Status: workflow.StatusSucceeded}, {Name: "build", Status: workflow.StatusFailed}}
	tests := []struct {
		name         string
		rows         []jobRow
		exactly      bool
		wantDone     bool
		wantErrs     []error
		wantMessages []string
	}{
		{name: "every row holds", rows: []jobRow{{name: "lint"}}, wantDone: true},
		{name: "an unlisted job, exactly", rows: []jobRow{{name: "lint"}}, exactly: true, wantErrs: []error{ErrNotMet}, wantMessages: []string{"job build is not in the table"}},
		{
			name:         "every failed row is named",
			rows:         []jobRow{{name: "lint", stage: "test"}, {name: "build", status: workflow.StatusSucceeded}},
			wantErrs:     []error{ErrNotMet, workflow.ErrUnexpectedStatus},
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
