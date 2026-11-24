// Package expect asserts on the run a scenario's expectations refer to, in the model of package service.
package expect

import (
	"errors"
	"fmt"
	"time"
)

var ErrNotMet = errors.New("expectation not met")

type bound bool

const (
	atMost  bound = true
	atLeast bound = false
)

func (b bound) check(what string, took, limit time.Duration) error {
	switch {
	case b == atMost && took > limit:
		return fmt.Errorf("%w: %s took %s, at most %s expected", ErrNotMet, what, took, limit)
	case b == atLeast && took < limit:
		return fmt.Errorf("%w: %s took %s, at least %s expected", ErrNotMet, what, took, limit)
	default:
		return nil
	}
}
