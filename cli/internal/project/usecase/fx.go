package usecase

import "go.uber.org/fx"

func NewFxOption() fx.Option {
	return fx.Provide(
		newGetProjectUseCase,
		newAddProjectUseCase,
		newUpdateProjectUseCase,
		newRemoveProjectUseCase,
		newFetchProjectUseCase,
		newReadProjectFileUseCase,
		newBrowseRepositoryUseCase,
	)
}
