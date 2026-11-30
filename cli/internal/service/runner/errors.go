package runner

import "errors"

var (
	errSetup          = errors.New("executor")
	errSkipped        = errors.New("executor: run cancelled")
	errDrained        = errors.New("executor: run drained")
	errNotImplemented = errors.New("executor: step not implemented")
	errNoSteps        = errors.New("executor: scenario has no steps")
)
