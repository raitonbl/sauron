package usecase

import "context"

type CancelExecutionRequest struct {
	ID    string         `json:"-"`
	State ExecutionState `json:"state"`
}

type CancelExecutionResult = Execution

func NewCancelExecutionUseCase(registry *executionRegistry) UseCase[CancelExecutionRequest, *CancelExecutionResult] {
	return UseCaseFunc[CancelExecutionRequest, *CancelExecutionResult](
		func(_ context.Context, req CancelExecutionRequest) (*CancelExecutionResult, error) {
			return registry.cancel(req.ID, req.State)
		})
}
