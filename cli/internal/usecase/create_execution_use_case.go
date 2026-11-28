package usecase

type CreateExecutionResult = Execution

func NewCreateExecutionUseCase(registry *executionRegistry) UseCase[CreateExecutionRequest, *CreateExecutionResult] {
	return UseCaseFunc[CreateExecutionRequest, *CreateExecutionResult](registry.create)
}
