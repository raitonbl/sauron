package usecase

import "context"

type DeleteExecutionRequest struct {
	ID string
}

type DeleteExecutionResult struct{}

func NewDeleteExecutionUseCase(registry *executionRegistry) UseCase[DeleteExecutionRequest, *DeleteExecutionResult] {
	return UseCaseFunc[DeleteExecutionRequest, *DeleteExecutionResult](
		func(_ context.Context, req DeleteExecutionRequest) (*DeleteExecutionResult, error) {
			if err := registry.remove(req.ID); err != nil {
				return nil, err
			}
			return &DeleteExecutionResult{}, nil
		})
}
