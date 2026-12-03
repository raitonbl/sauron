package runner

import (
	"errors"
	"fmt"
	"slices"

	"github.com/cucumber/godog"
)

func admissionEndedError(cause error) error {
	if errors.Is(cause, errDrained) {
		return cause
	}
	return fmt.Errorf("%w: %w", errRunCancelled, cause)
}

func stepIndexOf(p *godog.Scenario, st *godog.Step) int {
	return slices.IndexFunc(p.Steps, func(s *godog.Step) bool { return s.Id == st.Id })
}
