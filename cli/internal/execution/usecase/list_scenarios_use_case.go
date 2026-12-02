package usecase

import (
	"context"
	"slices"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type ListScenariosRequest struct {
	ExecutionID string
	FeatureID   string
	State       string
	appusecase.PageRequest
}

type ListScenariosResult = appusecase.Page[Scenario]

func newListScenariosUseCase(executions service.ExecutionService) appusecase.UseCase[ListScenariosRequest, *ListScenariosResult] {
	return appusecase.NewUseCase(
		func(_ context.Context, req ListScenariosRequest) (*ListScenariosResult, error) {
			if req.State != "" && !slices.Contains(model.ScenarioStates, model.State(req.State)) {
				return nil, invalidStateFilter("the list cannot be filtered")
			}
			var (
				all     []Scenario
				eventID string
			)
			err := executions.View(req.ExecutionID, func(snapshot model.ExecutionSnapshot, run *model.RunState) {
				eventID = snapshot.EventID
				for s := range run.Scenarios() {
					if (req.FeatureID == "" || s.FeatureID == req.FeatureID) && (req.State == "" || string(s.State) == req.State) {
						all = append(all, listedScenarioOf(s))
					}
				}
			})
			if err != nil {
				return nil, executionErrorOf(req.ExecutionID, err)
			}
			return appusecase.NewPage(all, req.PageRequest, eventID), nil
		})
}
