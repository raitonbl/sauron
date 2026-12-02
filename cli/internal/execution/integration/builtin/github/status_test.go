package github

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		status, conclusion string
		want               service.Status
		wantErr            error
	}{
		{status: "queued", want: service.StatusPending},
		{status: "requested", want: service.StatusPending},
		{status: "pending", want: service.StatusPending},
		{status: "in_progress", want: service.StatusRunning},
		{status: "waiting", want: service.StatusWaiting},
		{status: "completed", conclusion: "success", want: service.StatusSucceeded},
		{status: "completed", conclusion: "failure", want: service.StatusFailed},
		{status: "completed", conclusion: "timed_out", want: service.StatusFailed},
		{status: "completed", conclusion: "cancelled", want: service.StatusCanceled},
		{status: "completed", conclusion: "skipped", want: service.StatusSkipped},
		{status: "completed", conclusion: "neutral", wantErr: errNoEquivalentStatus},
		{status: "completed", conclusion: "action_required", wantErr: errNoEquivalentStatus},
		{status: "completed", conclusion: "stale", wantErr: errNoEquivalentStatus},
		{status: "unknown", wantErr: errNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.status+"/"+tt.conclusion, func(t *testing.T) {
			// Arrange
			status, conclusion := tt.status, tt.conclusion

			// Act
			got, err := runSource{}.toStatus(status, conclusion)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
