package usecase

import "context"

type UseCase[R, O any] interface {
	Execute(ctx context.Context, req R) (O, error)
}
