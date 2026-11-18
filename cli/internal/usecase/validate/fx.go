package validate

import "go.uber.org/fx"

// NewFxOptions provides the validate use case as usecase.UseCase[Request, *Result].
func NewFxOptions() fx.Option {
	return fx.Provide(NewUseCase)
}
