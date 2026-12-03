package expect

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestSelectJobs(t *testing.T) {
	// Arrange
	jobs := []Job{{Name: "test: [a]"}, {Name: "test: [b]"}, {Name: "lint"}}

	// Act
	got := Expectations[int64]{}.selectJobs(jobs, "test", matchesJobOrMember)

	// Assert
	assert.Equal(t, []Job{{Name: "test: [a]"}, {Name: "test: [b]"}}, got)
}

func TestAllFinished(t *testing.T) {
	tests := []struct {
		name    string
		jobs    []Job
		wantErr error
		wantMsg string
	}{
		{name: "every job finished", jobs: []Job{{Name: "a", Status: service.StatusSucceeded}, {Name: "b", Status: service.StatusFailed}}},
		{name: "one still runs", jobs: []Job{{Name: "a", Status: service.StatusSucceeded}, {Name: "b", Status: service.StatusRunning}}, wantErr: watch.ErrNotYet, wantMsg: `job "b" is RUNNING`},
		{name: "one waits for a user", jobs: []Job{{Name: "a", Status: service.StatusWaiting}}, wantErr: service.ErrUnexpectedStatus, wantMsg: "job a: unexpected status: WAITING, waiting for a user"},
		{name: "a status with no equivalent", jobs: []Job{{Name: "a", StatusErr: errNoEquivalent}}, wantErr: errNoEquivalent, wantMsg: "status has no equivalent (job a)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			jobs := tt.jobs

			// Act
			err := Expectations[int64]{}.allFinished(jobs)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr != nil {
				assert.EqualError(t, err, tt.wantMsg)
			}
		})
	}
}

func TestAllJobsReached(t *testing.T) {
	tests := []struct {
		name    string
		jobs    []Job
		wantErr error
		wantMsg string
	}{
		{name: "every member reached it", jobs: []Job{{Name: "a", Status: service.StatusWaiting}, {Name: "b", Status: service.StatusWaiting}}},
		{name: "one is still coming", jobs: []Job{{Name: "a", Status: service.StatusWaiting}, {Name: "b", Status: service.StatusPending}}, wantErr: watch.ErrNotYet, wantMsg: `job "b" is PENDING`},
		{name: "one ended otherwise", jobs: []Job{{Name: "a", Status: service.StatusSkipped}}, wantErr: service.ErrUnexpectedStatus, wantMsg: "job a: unexpected status: ended SKIPPED, expected WAITING"},
		{name: "a status with no equivalent", jobs: []Job{{Name: "a", StatusErr: errNoEquivalent}}, wantErr: errNoEquivalent, wantMsg: "status has no equivalent (job a)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			jobs := tt.jobs

			// Act
			err := Expectations[int64]{}.allJobs(jobs, Expectations[int64]{}.reached(service.StatusWaiting))

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr != nil {
				assert.EqualError(t, err, tt.wantMsg)
			}
		})
	}
}

func TestParseJobRef(t *testing.T) {
	tests := []struct {
		ref  string
		want JobRef
	}{
		{ref: "build", want: JobRef{Name: "build"}},
		{ref: "build[linux, 18]", want: JobRef{Name: "build", MatrixValues: "linux, 18", IsMatrixMember: true}},
		{ref: "build[]", want: JobRef{Name: "build", IsMatrixMember: true}},
		{ref: "build[linux", want: JobRef{Name: "build[linux"}},
		{ref: "build]", want: JobRef{Name: "build]"}},
		{ref: "[linux]", want: JobRef{Name: "[linux]"}},
		{ref: "", want: JobRef{}},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			// Arrange
			ref := tt.ref

			// Act
			got := ParseJobRef(ref)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
