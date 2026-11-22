package usecase

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/service/mock"
)

func TestRunUseCaseExecute(t *testing.T) {
	errBoom := errors.New("boom")
	plan := service.ExecutionPlan{Path: "books/smoke", LogDir: "out"}
	result := &service.ExecutionResult{Features: []service.FeatureResult{{Source: service.Source{Path: "books/smoke/a.feature", Book: "smoke"}}}}
	tests := []struct {
		name    string
		result  *service.ExecutionResult
		err     error
		want    *RunResult
		wantErr error
	}{
		{name: "hands the request to the execution service", result: result, want: result},
		{name: "returns the execution service's error", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			executions.On("Run", mock.Anything, plan).Return(tt.result, tt.err).Once()

			// Act
			got, err := NewRunUseCase(executions).Execute(t.Context(), RunRequest{Path: plan.Path, LogDir: plan.LogDir})

			// Assert
			executions.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Same(t, tt.want, got)
		})
	}
}
