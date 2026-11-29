package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type DeleteExecutionRequest struct {
	ID string
}

type DeleteExecutionResult struct{}

func NewDeleteExecutionUseCase(executions service.ExecutionService) UseCase[DeleteExecutionRequest, *DeleteExecutionResult] {
	return UseCaseFunc[DeleteExecutionRequest, *DeleteExecutionResult](
		func(_ context.Context, req DeleteExecutionRequest) (*DeleteExecutionResult, error) {
			if err := executions.Remove(req.ID); err != nil {
				return nil, schedulerError(req.ID, err)
			}
			return &DeleteExecutionResult{}, nil
		})
}
