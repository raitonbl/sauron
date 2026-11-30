package expect

import (
	"fmt"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

type durationBound bool

const (
	atMost  durationBound = true
	atLeast durationBound = false
)

func (b durationBound) check(what string, took, limit time.Duration) error {
	switch {
	case b == atMost && took > limit:
		return &step.MismatchError{Expected: "at most " + limit.String(), Actual: took.String(), Err: fmt.Errorf("%w: %s took %s, at most %s expected", ErrNotMet, what, took, limit)}
	case b == atLeast && took < limit:
		return &step.MismatchError{Expected: "at least " + limit.String(), Actual: took.String(), Err: fmt.Errorf("%w: %s took %s, at least %s expected", ErrNotMet, what, took, limit)}
	default:
		return nil
	}
}
