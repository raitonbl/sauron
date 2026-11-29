package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestRunUseCaseExecute(t *testing.T) {
	drain := make(chan struct{})
	bus := event.New[service.Event]()
	plan := service.ExecutionPlan{Path: "collections/smoke", ReportDir: "out", Events: bus, Drain: drain}
	result := &service.ExecutionResult{Results: []service.ScenarioResult{{Scenario: service.Scenario{Source: service.Source{Path: "collections/smoke/a.feature", Collection: "smoke"}}, Outcome: service.OutcomePassed}}}
	tests := []struct {
		name    string
		result  *service.ExecutionResult
		err     error
		want    *RunResult
		wantErr error
	}{
		{name: "hands the request to the execution service", result: result, want: result},
		{name: "returns the execution service's error", err: errBoom, wantErr: errBoom},
		{name: "returns what ran with the execution service's error", result: result, err: errBoom, want: result, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedRunner{}
			executions.On("Run", mock.Anything, plan).Return(tt.result, tt.err).Once()

			// Act
			got, err := NewRunUseCase(executions).Execute(t.Context(), RunRequest{Path: plan.Path, ReportDir: plan.ReportDir, Events: bus, Drain: drain})

			// Assert
			executions.AssertExpectations(t)
			assert.Same(t, tt.want, got)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
