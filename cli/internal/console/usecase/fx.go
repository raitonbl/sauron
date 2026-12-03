package usecase

import "go.uber.org/fx"

func NewFxOption() fx.Option {
	return fx.Provide(
		newGetInfoUseCase,
		newGetConfigurationUseCase,
		newListProjectsUseCase,
	)
}
