package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type GetScenarioRequest struct {
	ExecutionID, ScenarioID string
}

type GetScenarioResult = Scenario

func newGetScenarioUseCase(executions service.ExecutionService) UseCase[GetScenarioRequest, *GetScenarioResult] {
	return newUseCase(
		func(_ context.Context, req GetScenarioRequest) (*GetScenarioResult, error) {
			var scenario *Scenario
			err := executions.View(req.ExecutionID, func(snapshot service.ExecutionSnapshot, run *service.RunState) {
				if s := run.Scenario(req.ScenarioID); s != nil {
					out := fullScenarioOf(s)
					out.EventID = snapshot.EventID
					scenario = &out
				}
			})
			if err != nil {
				return nil, executionErrorOf(req.ExecutionID, err)
			}
			if scenario == nil {
				return nil, notFound("scenario", req.ScenarioID)
			}
			return scenario, nil
		})
}
