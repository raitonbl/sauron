package argo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/workflow"
)

func TestToStatus(t *testing.T) {
	tests := []struct {
		phase   string
		waiting bool
		want    workflow.Status
		wantErr error
	}{
		{phase: "", want: workflow.StatusPending},
		{phase: "Pending", want: workflow.StatusPending},
		{phase: "Running", want: workflow.StatusRunning},
		{phase: "Running", waiting: true, want: workflow.StatusWaiting},
		{phase: "Succeeded", waiting: true, want: workflow.StatusSucceeded},
		{phase: "Failed", want: workflow.StatusFailed},
		{phase: "Error", want: workflow.StatusFailed},
		{phase: "Skipped", want: workflow.StatusSkipped},
		{phase: "Omitted", want: workflow.StatusSkipped},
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
