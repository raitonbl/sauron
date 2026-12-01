// Package usecase holds what the commands run, knowing nothing of who calls them.
package usecase

import "context"

type UseCase[R, O any] interface {
	Execute(ctx context.Context, req R) (O, error)
}

type useCaseFunc[R, O any] func(context.Context, R) (O, error)

func (f useCaseFunc[R, O]) Execute(ctx context.Context, req R) (O, error) { return f(ctx, req) }

func newUseCase[R, O any](f func(context.Context, R) (O, error)) UseCase[R, O] {
	return useCaseFunc[R, O](f)
}
