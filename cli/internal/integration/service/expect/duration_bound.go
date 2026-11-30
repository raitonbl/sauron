package expect

import (
	"fmt"
	"time"
)

type durationBound bool

const (
	atMost  durationBound = true
	atLeast durationBound = false
)

func (b durationBound) check(what string, took, limit time.Duration) error {
	switch {
	case b == atMost && took > limit:
		return fmt.Errorf("%w: %s took %s, at most %s expected", ErrNotMet, what, took, limit)
	case b == atLeast && took < limit:
		return fmt.Errorf("%w: %s took %s, at least %s expected", ErrNotMet, what, took, limit)
	default:
		return nil
	}
}
