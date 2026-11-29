package runner

import "errors"

var (
	errSetup   = errors.New("executor")
	errSkipped = errors.New("executor: run cancelled")
	errDrained = errors.New("executor: run drained")
	errNoSteps = errors.New("executor: scenario has no steps")
)
