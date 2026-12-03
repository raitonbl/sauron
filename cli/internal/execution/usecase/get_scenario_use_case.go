package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type GetScenarioRequest struct {
	ExecutionID, ScenarioID string
}

type GetScenarioResult = Scenario

func newGetScenarioUseCase(executions service.ExecutionService) appusecase.UseCase[GetScenarioRequest, *GetScenarioResult] {
	return appusecase.NewUseCase(
		func(_ context.Context, req GetScenarioRequest) (*GetScenarioResult, error) {
			var scenario *Scenario
			err := executions.View(req.ExecutionID, func(snapshot model.ExecutionSnapshot, run *model.RunState) {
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
				return nil, appusecase.NotFound("scenario", req.ScenarioID)
			}
			return scenario, nil
		})
}
