package expect

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

var errNoEquivalent = errors.New("status has no equivalent")

// member matches a job and its matrix members, named "name: [values]".
func member(ref, name string) bool {
	return name == ref || strings.HasPrefix(name, ref+": [")
}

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
		{name: "every job finished", jobs: []Job{{Name: "a", Status: provider.StatusSucceeded}, {Name: "b", Status: provider.StatusFailed}}, wantDone: true},
		{name: "one still runs", jobs: []Job{{Name: "a", Status: provider.StatusSucceeded}, {Name: "b", Status: provider.StatusRunning}}, wantPending: `job "b" is RUNNING`},
		{name: "one waits for a user", jobs: []Job{{Name: "a", Status: provider.StatusWaiting}}, wantErr: provider.ErrUnexpectedStatus},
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

func TestAllReached(t *testing.T) {
	tests := []struct {
		name        string
		jobs        []Job
		wantPending string
		wantDone    bool
		wantErr     error
	}{
		{name: "every member reached it", jobs: []Job{{Name: "a", Status: provider.StatusWaiting}, {Name: "b", Status: provider.StatusWaiting}}, wantDone: true},
		{name: "one is still coming", jobs: []Job{{Name: "a", Status: provider.StatusWaiting}, {Name: "b", Status: provider.StatusPending}}, wantPending: `job "b" is PENDING`},
		{name: "one ended otherwise", jobs: []Job{{Name: "a", Status: provider.StatusSkipped}}, wantErr: provider.ErrUnexpectedStatus},
		{name: "a status with no equivalent", jobs: []Job{{Name: "a", StatusErr: errNoEquivalent}}, wantErr: errNoEquivalent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			jobs := tt.jobs

			// Act
			pending, done, err := allReached(jobs, provider.StatusWaiting)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPending, pending)
			assert.Equal(t, tt.wantDone, done)
		})
	}
}
