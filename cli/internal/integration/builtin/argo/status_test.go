package argo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		phase   string
		waiting bool
		want    provider.Status
		wantErr error
	}{
		{phase: "", want: provider.StatusPending},
		{phase: "Pending", want: provider.StatusPending},
		{phase: "Running", want: provider.StatusRunning},
		{phase: "Running", waiting: true, want: provider.StatusWaiting},
		{phase: "Succeeded", waiting: true, want: provider.StatusSucceeded},
		{phase: "Failed", want: provider.StatusFailed},
		{phase: "Error", want: provider.StatusFailed},
		{phase: "Skipped", want: provider.StatusSkipped},
		{phase: "Omitted", want: provider.StatusSkipped},
		{phase: "Unknown", wantErr: ErrNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.phase, func(t *testing.T) {
			// Arrange
			phase, waiting := tt.phase, tt.waiting

			// Act
			got, err := toStatus(phase, waiting)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIsStep(t *testing.T) {
	tests := []struct {
		nodeType string
		want     bool
	}{
		{"Pod", true}, {"Container", true}, {"Suspend", true}, {"Retry", true}, {"HTTP", true}, {"Plugin", true}, {"Skipped", true},
		{"Steps", false}, {"StepGroup", false}, {"DAG", false}, {"TaskGroup", false},
	}
	for _, tt := range tests {
		t.Run(tt.nodeType, func(t *testing.T) {
			// Arrange
			nodeType := tt.nodeType

			// Act
			got := isStep(nodeType)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
