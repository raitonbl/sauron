package usecase

import (
	"context"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type DeleteExecutionRequest struct {
	ID string
}

type DeleteExecutionResult struct{}

func newDeleteExecutionUseCase(executions service.ExecutionService) appusecase.UseCase[DeleteExecutionRequest, *DeleteExecutionResult] {
	return appusecase.NewUseCase(
		func(_ context.Context, req DeleteExecutionRequest) (*DeleteExecutionResult, error) {
			if err := executions.Remove(req.ID); err != nil {
				return nil, executionErrorOf(req.ID, err)
			}
			return &DeleteExecutionResult{}, nil
		})
}
