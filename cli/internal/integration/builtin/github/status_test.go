package github

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/workflow"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		status, conclusion string
		want               workflow.Status
		wantErr            error
	}{
		{status: "queued", want: workflow.StatusPending},
		{status: "requested", want: workflow.StatusPending},
		{status: "pending", want: workflow.StatusPending},
		{status: "in_progress", want: workflow.StatusRunning},
		{status: "waiting", want: workflow.StatusWaiting},
		{status: "completed", conclusion: "success", want: workflow.StatusSucceeded},
		{status: "completed", conclusion: "failure", want: workflow.StatusFailed},
		{status: "completed", conclusion: "timed_out", want: workflow.StatusFailed},
		{status: "completed", conclusion: "cancelled", want: workflow.StatusCanceled},
		{status: "completed", conclusion: "skipped", want: workflow.StatusSkipped},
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
