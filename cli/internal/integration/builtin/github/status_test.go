package github

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		status, conclusion string
		want               provider.Status
		wantErr            error
	}{
		{status: "queued", want: provider.StatusPending},
		{status: "requested", want: provider.StatusPending},
		{status: "pending", want: provider.StatusPending},
		{status: "in_progress", want: provider.StatusRunning},
		{status: "waiting", want: provider.StatusWaiting},
		{status: "completed", conclusion: "success", want: provider.StatusSucceeded},
		{status: "completed", conclusion: "failure", want: provider.StatusFailed},
		{status: "completed", conclusion: "timed_out", want: provider.StatusFailed},
		{status: "completed", conclusion: "cancelled", want: provider.StatusCanceled},
		{status: "completed", conclusion: "skipped", want: provider.StatusSkipped},
		{status: "completed", conclusion: "neutral", wantErr: ErrNoEquivalentStatus},
		{status: "completed", conclusion: "action_required", wantErr: ErrNoEquivalentStatus},
		{status: "completed", conclusion: "stale", wantErr: ErrNoEquivalentStatus},
		{status: "unknown", wantErr: ErrNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.status+"/"+tt.conclusion, func(t *testing.T) {
			// Arrange
			status, conclusion := tt.status, tt.conclusion

			// Act
			got, err := toStatus(status, conclusion)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
