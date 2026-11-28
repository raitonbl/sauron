package usecase

import "context"

type CancelExecutionRequest struct {
	ID    string         `json:"-"`
	State ExecutionState `json:"state"`
}

type CancelExecutionResult = Execution

type cancelExecutionUseCase struct {
	registry *executionRegistry
}

func NewCancelExecutionUseCase(registry *executionRegistry) UseCase[CancelExecutionRequest, *CancelExecutionResult] {
	return &cancelExecutionUseCase{registry: registry}
}

func (u *cancelExecutionUseCase) Execute(_ context.Context, req CancelExecutionRequest) (*CancelExecutionResult, error) {
	return u.registry.cancel(req.ID, req.State)
}
