package runner

import "errors"

var (
	errSetup          = errors.New("runner")
	errRunCancelled   = errors.New("runner: run cancelled")
	errDrained        = errors.New("runner: run drained")
	errNotImplemented = errors.New("runner: step not implemented")
	errNoSteps        = errors.New("runner: scenario has no steps")
	errNoSource       = errors.New("runner: the plan has no project source")
)
