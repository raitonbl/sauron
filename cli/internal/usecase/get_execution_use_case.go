package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type GetExecutionRequest struct {
	ID string
}

type GetExecutionResult = Execution

func newGetExecutionUseCase(executions service.ExecutionService) UseCase[GetExecutionRequest, *GetExecutionResult] {
	return newUseCase(
		func(_ context.Context, req GetExecutionRequest) (*GetExecutionResult, error) {
			snapshot, err := executions.Get(req.ID)
			if err != nil {
				return nil, executionErrorOf(req.ID, err)
			}
			execution := executionOf(snapshot)
			return &execution, nil
		})
}
