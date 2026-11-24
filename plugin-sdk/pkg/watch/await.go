package watch

import (
	"context"
	"errors"
	"fmt"
)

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
func Await[T any](ctx context.Context, probe func(context.Context) (T, error), c Check[T], opts ...Option) error {
	pending, err := Until(ctx, func(ctx context.Context) (string, bool, error) {
		v, err := probe(ctx)
		if errors.Is(err, ErrNotYet) {
			return err.Error(), false, nil
		}
		if err != nil {
			return "", false, err
		}
		return c(v)
	}, opts...)
	if errors.Is(err, ErrExpired) && pending != "" {
		return fmt.Errorf("%w: %s", err, pending)
	}
	return err //nolint:wrapcheck // the caller adds its provider's prefix
}
