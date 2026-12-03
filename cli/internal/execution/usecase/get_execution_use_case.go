package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type GetExecutionRequest struct {
	ID string
}

type GetExecutionResult = Execution

func newGetExecutionUseCase(executions service.ExecutionService) appusecase.UseCase[GetExecutionRequest, *GetExecutionResult] {
	return appusecase.NewUseCase(
		func(_ context.Context, req GetExecutionRequest) (*GetExecutionResult, error) {
			snapshot, err := executions.Get(req.ID)
			if err != nil {
				return nil, executionErrorOf(req.ID, err)
			}
			execution := NewExecution(snapshot)
			return &execution, nil
		})
}
