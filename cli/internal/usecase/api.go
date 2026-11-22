// Package usecase holds what the commands run, knowing nothing of who calls them: the
// one contract, UseCase, and the run, validate and vocabulary use cases that implement
// it. types.go holds every request and result, fx.go the options that add each one to
// a graph, and <name>_use_case.go each implementation; every name carries its use case.
package usecase

import "context"

// UseCase performs one use case: it takes a request R and returns an output O.
type UseCase[R, O any] interface {
	Execute(ctx context.Context, req R) (O, error)
}
