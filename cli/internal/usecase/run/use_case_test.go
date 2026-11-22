package run

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	orchestratormock "github.com/delfimarime/hecate/cli/internal/engine/orchestrator/mock"
)

func TestUseCaseExecute(t *testing.T) {
	errBoom := errors.New("boom")
	plan := orchestrator.Plan{Paths: []string{"books/smoke"}, LogDir: "out"}
	result := &orchestrator.Result{Units: []orchestrator.UnitResult{{Unit: orchestrator.Unit{Path: "books/smoke"}}}}
	tests := []struct {
		name    string
		result  *orchestrator.Result
		err     error
		want    *Result
		wantErr error
	}{
		{name: "hands the request to the orchestrator", result: result, want: result},
		{name: "returns the orchestrator's error", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			orch := &orchestratormock.MockBasedOrchestrator{}
			orch.On("Run", mock.Anything, plan).Return(tt.result, tt.err).Once()

			// Act
			got, err := NewUseCase(orch).Execute(t.Context(), Request{Paths: plan.Paths, LogDir: plan.LogDir})

			// Assert
			orch.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Same(t, tt.want, got)
		})
	}
}
