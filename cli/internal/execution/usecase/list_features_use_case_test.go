package usecase

import (
	"testing"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
)

func TestListFeaturesUseCase(t *testing.T) {
	started, sc := startedRunOfTwoScenarios(t)
	running := []model.Event{started, model.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)}}
	tests := []struct {
		name     string
		view     viewArrangement
		events   []model.Event
		wantLen  int
		wantKind appusecase.ErrorKind
	}{
		{name: "one feature", view: expectView, events: running, wantLen: 1},
		{name: "unknown execution", view: expectNoExecution, wantKind: appusecase.ErrorKindNotFound},
		{name: "before RunStartedEvent", view: expectView, wantLen: 0},
		{name: "the event id is the snapshot's", view: expectView, events: running, wantLen: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			executions := &servicemock.MockBasedExecutionService{}
			tt.view(executions, testExecutionID, viewedSnapshot("/home/dev/reports/release-check"), tt.events...)
			uc := newListFeaturesUseCase(executions)

			// Act
			got, err := uc.Execute(t.Context(), ListFeaturesRequest{ExecutionID: testExecutionID})

			// Assert
			assertOnlyViewed(t, executions, 1)
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				requireRefusal(t, err, tt.wantKind)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.Items)
			require.Len(t, got.Items, tt.wantLen)
			assert.Equal(t, tt.wantLen, got.Total)
			assert.Equal(t, testViewEventID, got.EventID)
			for _, f := range got.Items {
				assert.Equal(t, testFeatureID, f.ID)
				assert.Equal(t, "Merge request pipelines", f.Name)
				assert.Equal(t, "gitlab/merge_request.feature", f.Path)
				assert.Equal(t, model.StateRunning, f.State)
				assert.Equal(t, 1, f.ScenarioCount.Running)
				assert.Equal(t, 1, f.ScenarioCount.Pending)
			}
		})
	}
}
