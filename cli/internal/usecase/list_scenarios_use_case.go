package usecase

import (
	"context"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type ListScenariosRequest struct {
	ExecutionID string
	FeatureID   string
	State       string
	PageRequest
}

type ListScenariosResult = Page[Scenario]

func newListScenariosUseCase(executions service.ExecutionService) UseCase[ListScenariosRequest, *ListScenariosResult] {
	return newUseCase(
		func(_ context.Context, req ListScenariosRequest) (*ListScenariosResult, error) {
			if req.State != "" && !slices.Contains(service.ScenarioStates, service.State(req.State)) {
				return nil, invalidStateFilter("the list cannot be filtered")
			}
			var (
				all     []Scenario
				eventID string
			)
			err := executions.View(req.ExecutionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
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
			return newPage(all, req.PageRequest, eventID), nil
		})
}
