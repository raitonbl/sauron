package usecase

import (
	"testing"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestGetScenarioUseCase(t *testing.T) {
	started, sc := startedRunOfTwoScenarios(t)
	events := []model.Event{
		started,
		model.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
		model.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)},
		model.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: testActivity(), At: atSecond(2)},
		model.StepFinishedEvent{Scenario: sc[0], Index: 0, Status: model.StepStatusPassed, At: atSecond(3)},
	}
	tests := []struct {
		name       string
		view       viewArrangement
		scenarioID string
		wantKind   appusecase.ErrorKind
		wantReason string
	}{
		{name: "found", view: expectView, scenarioID: testScenarioA},
		{name: "unknown scenario", view: expectView, scenarioID: unknownID, wantKind: appusecase.ErrorKindNotFound, wantReason: "no such scenario"},
		{name: "unknown execution", view: expectNoExecution, scenarioID: testScenarioA, wantKind: appusecase.ErrorKindNotFound, wantReason: "no such execution"},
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
			assert.Equal(t, model.StatePassed, got.Step[0].State)
			require.NotNil(t, got.Step[0].DurationMillis)
			assert.Equal(t, int64(1000), *got.Step[0].DurationMillis)
			require.NotNil(t, got.Engine)
			assert.Equal(t, "a17c3e9", got.Engine.Commit)
			got.Step[0].State = model.StateFailed
			again, err := uc.Execute(t.Context(), req)
			require.NoError(t, err)
			assert.Equal(t, model.StatePassed, again.Step[0].State)
		})
	}
}
