package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		native string
		want   provider.Status
	}{
		{"created", provider.StatusPending},
		{"pending", provider.StatusPending},
		{"preparing", provider.StatusPending},
		{"waiting_for_resource", provider.StatusPending},
		{"scheduled", provider.StatusPending},
		{"running", provider.StatusRunning},
		{"canceling", provider.StatusRunning},
		{"manual", provider.StatusWaiting},
		{"success", provider.StatusSucceeded},
		{"failed", provider.StatusFailed},
		{"canceled", provider.StatusCanceled},
		{"skipped", provider.StatusSkipped},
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
