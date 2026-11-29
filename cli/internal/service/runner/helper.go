package runner

import (
	"errors"
	"fmt"
	"slices"

	"github.com/cucumber/godog"
)

// skipped is the error of a scenario that the run stopped admitting, for the admission's cause.
func skipped(cause error) error {
	if errors.Is(cause, errDrained) {
		return cause
	}
	return fmt.Errorf("%w: %w", errSkipped, cause)
}

// stepIndexOf is st's 0-based index in p, by its id.
func stepIndexOf(p *godog.Scenario, st *godog.Step) int {
	return slices.IndexFunc(p.Steps, func(s *godog.Step) bool { return s.Id == st.Id })
}
