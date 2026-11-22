// Package expect asserts on the run a scenario's expectations refer to, in the model
// of package service. A Locator, such as lifecycle.Runs, locates the run; a provider
// implements Source, reading the run's workflow and jobs; Expectations implements
// every workflow and job expectation on top of both, so providers differ only in how
// they read.
package expect

import (
	"errors"
	"fmt"
	"time"
)

// ErrNotMet is returned by an expectation that does not hold.
var ErrNotMet = errors.New("expectation not met")

// bound is the side of a duration expectation: at most or at least.
type bound bool

const (
	atMost  bound = true
	atLeast bound = false
)

// check compares what took took with limit.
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
