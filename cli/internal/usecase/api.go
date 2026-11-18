// Package usecase holds the one contract every use case implements. Each use case
// lives in its own sub-package (run, validate, ...) with its request and output types,
// and knows nothing of who calls it.
package usecase

import "context"

// UseCase performs one use case: it takes a request R and returns an output O.
type UseCase[R, O any] interface {
	Execute(ctx context.Context, req R) (O, error)
}
