package argo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		phase   string
		waiting bool
		want    service.Status
		wantErr error
	}{
		{phase: "", want: service.StatusPending},
		{phase: "Pending", want: service.StatusPending},
		{phase: "Running", want: service.StatusRunning},
		{phase: "Running", waiting: true, want: service.StatusWaiting},
		{phase: "Succeeded", waiting: true, want: service.StatusSucceeded},
		{phase: "Failed", want: service.StatusFailed},
		{phase: "Error", want: service.StatusFailed},
		{phase: "Skipped", want: service.StatusSkipped},
		{phase: "Omitted", want: service.StatusSkipped},
		{phase: "Unknown", wantErr: errNoEquivalentStatus},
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
			got := (&Workflow{}).isStep(nodeType)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
