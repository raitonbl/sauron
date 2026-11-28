// Package usecase holds what the commands run, knowing nothing of who calls them.
package usecase

import "context"

type UseCase[R, O any] interface {
	Execute(ctx context.Context, req R) (O, error)
}

type UseCaseFunc[R, O any] func(context.Context, R) (O, error)

func (f UseCaseFunc[R, O]) Execute(ctx context.Context, req R) (O, error) { return f(ctx, req) }
