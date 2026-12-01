package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

func TestGetScenarioUseCase(t *testing.T) {
	started, sc := startedRunOfTwoScenarios(t)
	events := []service.Event{
		started,
		service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
		service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)},
		service.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: testActivity(), At: atSecond(2)},
		service.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: service.StepStatusPassed, At: atSecond(3)},
	}
	tests := []struct {
		name       string
		view       viewArrangement
		scenarioID string
		wantKind   ErrorKind
		wantReason string
	}{
		{name: "found", view: expectView, scenarioID: testScenarioA},
		{name: "unknown scenario", view: expectView, scenarioID: unknownID, wantKind: ErrorKindNotFound, wantReason: "no such scenario"},
		{name: "unknown execution", view: expectNoExecution, scenarioID: testScenarioA, wantKind: ErrorKindNotFound, wantReason: "no such execution"},
		{name: "the event id is the snapshot's", view: expectView, scenarioID: testScenarioA},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot("/home/dev/reports/release-check"), events...)
			req := GetScenarioRequest{ExecutionID: testExecutionID, ScenarioID: tt.scenarioID}
			uc := newGetScenarioUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			assertOnlyViewed(t, executions, 1)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantReason, refused.Reason)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testScenarioA, got.ID)
			assert.Equal(t, testViewEventID, got.EventID)
			require.Len(t, got.Step, 2)
			assert.Equal(t, service.StatePassed, got.Step[0].State)
			require.NotNil(t, got.Step[0].DurationMillis)
			assert.Equal(t, int64(1000), *got.Step[0].DurationMillis)
			require.NotNil(t, got.Engine)
			assert.Equal(t, "a17c3e9", got.Engine.Commit)
			got.Step[0].State = service.StateFailed
			again, err := uc.Execute(t.Context(), req)
			require.NoError(t, err)
			assert.Equal(t, service.StatePassed, again.Step[0].State)
		})
	}
}
