package usecase

import "context"

type CreateExecutionResult = Execution

type createExecutionUseCase struct {
	registry *executionRegistry
}

func NewCreateExecutionUseCase(registry *executionRegistry) UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	return &createExecutionUseCase{registry: registry}
}

func (u *createExecutionUseCase) Execute(ctx context.Context, req CreateExecutionRequest) (*CreateExecutionResult, error) {
	return u.registry.create(ctx, req)
}
