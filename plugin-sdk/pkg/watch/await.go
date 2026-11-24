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

// Check looks once at what an expectation watches. A nil error ends the watch, an
// error that is ErrNotYet says what it still waits for, and any other error fails the
// expectation at once.
type Check[T any] func(T) error

// Await watches what probe reads until c is done or fails, or ctx ends. A probe error
// that is ErrNotYet keeps the watch waiting. On expiry, the error says what was still
// awaited.
func Await[T any](ctx context.Context, probe Probe[T], c Check[T], opts ...Option) error {
	pending, err := Until(ctx, func(ctx context.Context) (string, error) {
		v, err := probe(ctx)
		if err == nil {
			err = c(v)
		}
		if errors.Is(err, ErrNotYet) {
			return err.Error(), err
		}
		return "", err
	}, opts...)
	if errors.Is(err, ErrExpired) && pending != "" {
		return fmt.Errorf("%w: %s", err, pending)
	}
	return err //nolint:wrapcheck // the caller adds its provider's prefix
}
