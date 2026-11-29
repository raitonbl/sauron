package runner

import (
	"errors"
	"fmt"
)

// skipped is the error of a scenario that the run stopped admitting, for the admission's cause.
func skipped(cause error) error {
	if errors.Is(cause, errDrained) {
		return cause
	}
	return fmt.Errorf("%w: %w", errSkipped, cause)
}
