package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		native string
		want   service.Status
	}{
		{"created", service.StatusPending},
		{"pending", service.StatusPending},
		{"preparing", service.StatusPending},
		{"waiting_for_resource", service.StatusPending},
		{"scheduled", service.StatusPending},
		{"running", service.StatusRunning},
		{"canceling", service.StatusRunning},
		{"manual", service.StatusWaiting},
		{"success", service.StatusSucceeded},
		{"failed", service.StatusFailed},
		{"canceled", service.StatusCanceled},
		{"skipped", service.StatusSkipped},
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
		{"Sauron's own spelling", "SUCCEEDED"},
		{"an empty status", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			native := tt.native

			// Act
			_, err := toStatus(native)

			// Assert
			require.ErrorIs(t, err, errNoEquivalentStatus)
			assert.ErrorContains(t, err, `"`+native+`"`)
		})
	}
}
