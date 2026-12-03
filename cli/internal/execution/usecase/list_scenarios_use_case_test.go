package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestListScenariosUseCase(t *testing.T) {
	started, sc := startedRunOfTwoScenarios(t)
	events := []model.Event{
		started,
		model.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)},
		model.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(2)},
		model.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: testActivity(), At: atSecond(2)},
	}
	notViewed := func(*servicemock.MockBasedExecutionService, string, model.ExecutionSnapshot, ...model.Event) {}
	tests := []struct {
		name      string
		view      viewArrangement
		req       ListScenariosRequest
		wantViews int
		wantIDs   []string
		wantTotal int
		wantKind  appusecase.ErrorKind
	}{
		{name: "all", view: expectView, wantViews: 1, wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
		{name: "feature", view: expectView, req: ListScenariosRequest{FeatureID: testFeatureID}, wantViews: 1, wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
		{name: "unknown feature", view: expectView, req: ListScenariosRequest{FeatureID: unknownID}, wantViews: 1, wantIDs: []string{}, wantTotal: 0},
		{name: "pending", view: expectView, req: ListScenariosRequest{State: "PENDING"}, wantViews: 1, wantIDs: []string{testScenarioB}, wantTotal: 1},
		{name: "not a state", view: notViewed, req: ListScenariosRequest{State: "nope"}, wantKind: appusecase.ErrorKindInvalid},
		{name: "offset and limit", view: expectView, req: ListScenariosRequest{PageRequest: appusecase.PageRequest{Offset: 1, Limit: 1}}, wantViews: 1, wantIDs: []string{testScenarioB}, wantTotal: 2},
		{name: "unknown execution", view: expectNoExecution, wantViews: 1, wantKind: appusecase.ErrorKindNotFound},
		{name: "the event id is the snapshot's", view: expectView, wantViews: 1, wantIDs: []string{testScenarioA, testScenarioB}, wantTotal: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot("/home/dev/reports/release-check"), events...)
			req := tt.req
			req.ExecutionID = testExecutionID
			uc := newListScenariosUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), req)

			// Assert
			assertOnlyViewed(t, executions, tt.wantViews)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				requireRefusal(t, err, tt.wantKind)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Items)
			ids := []string{}
			for _, s := range got.Items {
				ids = append(ids, s.ID)
				p := jsonObject(t, s)
				assert.NotContains(t, p, "step")
				assert.NotContains(t, p, "engine")
			}
			assert.Equal(t, tt.wantIDs, ids)
			assert.Equal(t, tt.wantTotal, got.Total)
			assert.Equal(t, testViewEventID, got.EventID)
		})
	}
}
