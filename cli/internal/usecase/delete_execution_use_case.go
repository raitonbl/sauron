package usecase

import "context"

type DeleteExecutionRequest struct {
	ID string
}

type DeleteExecutionResult struct{}

type deleteExecutionUseCase struct {
	registry *executionRegistry
}

func NewDeleteExecutionUseCase(registry *executionRegistry) UseCase[DeleteExecutionRequest, *DeleteExecutionResult] {
	return &deleteExecutionUseCase{registry: registry}
}

func (u *deleteExecutionUseCase) Execute(_ context.Context, req DeleteExecutionRequest) (*DeleteExecutionResult, error) {
	if err := u.registry.remove(req.ID); err != nil {
		return nil, err
	}
	return &DeleteExecutionResult{}, nil
}
