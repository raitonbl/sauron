// Package expect checks the expectations of the language against what a provider's
// engine reads back, in the model of pkg/sdk/workflow. A provider implements Source,
// reading its workflow and jobs; Expectations implements every workflow and job
// expectation on top of it, so providers differ only in how they read.
package expect

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
)

// ErrNotMet is returned by an expectation that does not hold.
var ErrNotMet = errors.New("expectation not met")

// ErrNotYet marks what a probe has not found yet, such as a workflow that has not
// appeared: Await keeps waiting on it.
var ErrNotYet = errors.New("not yet")

// notYet is an error that says what has not appeared yet, and is ErrNotYet.
type notYet string

func (n notYet) Error() string      { return string(n) }
func (notYet) Is(target error) bool { return target == ErrNotYet }

// NotYet returns an error that is ErrNotYet and reads what.
func NotYet(what string) error {
	return notYet(what)
}

// Check looks once at what an expectation watches. pending says what it still waits
// for, done ends the watch, and an error fails the expectation at once.
type Check[T any] func(T) (pending string, done bool, err error)

// Await watches what probe reads until c is done or fails, or ctx ends. A probe error
// that is ErrNotYet keeps the watch waiting. On expiry, the error says what c was
// still waiting for.
func Await[T any](ctx context.Context, probe func(context.Context) (T, error), c Check[T]) error {
	pending, err := watch.Until(ctx, func(ctx context.Context) (string, bool, error) {
		v, err := probe(ctx)
		if errors.Is(err, ErrNotYet) {
			return err.Error(), false, nil
		}
		if err != nil {
			return "", false, err
		}
		return c(v)
	})
	if errors.Is(err, watch.ErrExpired) && pending != "" {
		return fmt.Errorf("%w: %s", err, pending)
	}
	return err //nolint:wrapcheck // the caller adds its provider's prefix
}

// Bound is the side of a duration expectation: at most or at least.
type Bound bool

const (
	AtMost  Bound = true
	AtLeast Bound = false
)

// Check compares what took took with limit.
func (b Bound) Check(what string, took, limit time.Duration) error {
	switch {
	case b == AtMost && took > limit:
		return fmt.Errorf("%w: %s took %s, at most %s expected", ErrNotMet, what, took, limit)
	case b == AtLeast && took < limit:
		return fmt.Errorf("%w: %s took %s, at least %s expected", ErrNotMet, what, took, limit)
	default:
		return nil
	}
}
