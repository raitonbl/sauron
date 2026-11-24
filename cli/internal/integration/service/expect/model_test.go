package expect

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

func TestSelect(t *testing.T) {
	// Arrange
	jobs := []Job{{Name: "test: [a]"}, {Name: "test: [b]"}, {Name: "lint"}}

	// Act
	got := selectJobs(jobs, "test", member)

	// Assert
	assert.Equal(t, []Job{{Name: "test: [a]"}, {Name: "test: [b]"}}, got)
}

func TestAllFinished(t *testing.T) {
	tests := []struct {
		name        string
		jobs        []Job
		wantPending string
		wantDone    bool
		wantErr     error
	}{
		{name: "every job finished", jobs: []Job{{Name: "a", Status: service.StatusSucceeded}, {Name: "b", Status: service.StatusFailed}}, wantDone: true},
		{name: "one still runs", jobs: []Job{{Name: "a", Status: service.StatusSucceeded}, {Name: "b", Status: service.StatusRunning}}, wantPending: `job "b" is RUNNING`},
		{name: "one waits for a user", jobs: []Job{{Name: "a", Status: service.StatusWaiting}}, wantErr: service.ErrUnexpectedStatus},
		{name: "a status with no equivalent", jobs: []Job{{Name: "a", StatusErr: errNoEquivalent}}, wantErr: errNoEquivalent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			jobs := tt.jobs

			// Act
			pending, done, err := AllFinished(jobs)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPending, pending)
			assert.Equal(t, tt.wantDone, done)
		})
	}
}

func TestAllJobsReached(t *testing.T) {
	tests := []struct {
		name        string
		jobs        []Job
		wantPending string
		wantDone    bool
		wantErr     error
	}{
		{name: "every member reached it", jobs: []Job{{Name: "a", Status: service.StatusWaiting}, {Name: "b", Status: service.StatusWaiting}}, wantDone: true},
		{name: "one is still coming", jobs: []Job{{Name: "a", Status: service.StatusWaiting}, {Name: "b", Status: service.StatusPending}}, wantPending: `job "b" is PENDING`},
		{name: "one ended otherwise", jobs: []Job{{Name: "a", Status: service.StatusSkipped}}, wantErr: service.ErrUnexpectedStatus},
		{name: "a status with no equivalent", jobs: []Job{{Name: "a", StatusErr: errNoEquivalent}}, wantErr: errNoEquivalent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			jobs := tt.jobs

			// Act
			pending, done, err := allJobs(jobs, reached(service.StatusWaiting))

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPending, pending)
			assert.Equal(t, tt.wantDone, done)
		})
	}
}

func TestParseJobRef(t *testing.T) {
	tests := []struct {
		ref        string
		wantName   string
		wantValues string
		wantOK     bool
	}{
		{ref: "build", wantName: "build"},
		{ref: "build[linux, 18]", wantName: "build", wantValues: "linux, 18", wantOK: true},
		{ref: "build[]", wantName: "build", wantOK: true},
		{ref: "build[linux", wantName: "build[linux"},
		{ref: "build]", wantName: "build]"},
		{ref: "[linux]", wantName: "[linux]"},
		{ref: "", wantName: ""},
	}
	for _, tt := range tests {
		t.Run(tt.ref, func(t *testing.T) {
			// Arrange
			ref := tt.ref

			// Act
			name, values, ok := ParseJobRef(ref)

			// Assert
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantValues, values)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}
