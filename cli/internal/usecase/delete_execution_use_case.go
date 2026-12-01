package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type DeleteExecutionRequest struct {
	ID string
}

type DeleteExecutionResult struct{}

func newDeleteExecutionUseCase(executions service.ExecutionService) UseCase[DeleteExecutionRequest, *DeleteExecutionResult] {
	return newUseCase(
		func(_ context.Context, req DeleteExecutionRequest) (*DeleteExecutionResult, error) {
			if err := executions.Remove(req.ID); err != nil {
				return nil, executionErrorOf(req.ID, err)
			}
			return &DeleteExecutionResult{}, nil
		})
}
