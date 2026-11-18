package run

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/delfimarime/hecate/cli/internal/usecase"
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
			orch := &orchestrator.MockBasedOrchestrator{}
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

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var uc usecase.UseCase[Request, *Result]
	app := fx.New(
		fx.NopLogger,
		fx.Provide(func() orchestrator.Orchestrator { return &orchestrator.MockBasedOrchestrator{} }),
		NewFxOptions(),
		fx.Populate(&uc),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}
