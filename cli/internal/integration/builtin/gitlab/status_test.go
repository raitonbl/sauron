package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/workflow"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		native string
		want   workflow.Status
	}{
		{"created", workflow.StatusPending},
		{"pending", workflow.StatusPending},
		{"preparing", workflow.StatusPending},
		{"waiting_for_resource", workflow.StatusPending},
		{"scheduled", workflow.StatusPending},
		{"running", workflow.StatusRunning},
		{"canceling", workflow.StatusRunning},
		{"manual", workflow.StatusWaiting},
		{"success", workflow.StatusSucceeded},
		{"failed", workflow.StatusFailed},
		{"canceled", workflow.StatusCanceled},
		{"skipped", workflow.StatusSkipped},
	}
	for _, tt := range tests {
		t.Run(tt.native, func(t *testing.T) {
			// Arrange
			native := tt.native

			// Act
			got, err := toStatus(native)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToStatusRejectsAStatusWithNoEquivalent(t *testing.T) {
	tests := []struct {
		name   string
		native string
	}{
		{"a status the specification leaves out", "waiting_for_callback"},
		{"a status GitLab may add", "teleporting"},
		{"Hecate's own spelling", "SUCCEEDED"},
		{"an empty status", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			native := tt.native

			// Act
			_, err := toStatus(native)

			// Assert
			require.ErrorIs(t, err, ErrNoEquivalentStatus)
			assert.ErrorContains(t, err, `"`+native+`"`)
		})
	}
}
