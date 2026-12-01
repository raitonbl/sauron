package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestGetExecutionUseCase(t *testing.T) {
	found := viewedSnapshot("/home/dev/reports/release-check")
	found.Count = service.ScenarioCount{Pending: 2}
	tests := []struct {
		name     string
		setup    func(executions *servicemock.MockBasedExecutionService)
		wantKind ErrorKind
	}{
		{name: "found", setup: func(executions *servicemock.MockBasedExecutionService) {
			executions.On("Get", testExecutionID).Return(found, nil).Once()
		}},
		{name: "unknown", wantKind: ErrorKindNotFound, setup: func(executions *servicemock.MockBasedExecutionService) {
			executions.On("Get", testExecutionID).Return(service.ExecutionSnapshot{}, service.ErrExecutionNotFound).Once()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.setup(executions)
			uc := newGetExecutionUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), GetExecutionRequest{ID: testExecutionID})

			// Assert
			executions.AssertExpectations(t)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, "no such execution", refused.Reason)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testExecutionID, got.ID)
			assert.Equal(t, service.ExecutionStateRunning, got.State)
			assert.Equal(t, testViewEventID, got.EventID)
			counts := jsonObject(t, got)["scenarioCount"].(map[string]any)
			assert.Len(t, counts, 7)
			assert.Equal(t, 2.0, counts["PENDING"])
		})
	}
}
