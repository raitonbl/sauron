package service

import (
	"time"
)

type ExecutionResult struct {
	// Planned is every scenario of the run, as RunStarted lists them.
	Planned []PlannedScenario
	// Results are the finished scenarios', in the order written.
	Results []ScenarioResult
}

func (r *ExecutionResult) Passed() bool {
	for _, s := range r.Results {
		if s.Outcome != OutcomePassed {
			return false
		}
	}
	return true
}

type ScenarioResult struct {
	Scenario Scenario
	Outcome  Outcome
	Reason   OutcomeReason
	// Step is the 1-based number of the step the scenario stopped at: its step count when
	// it passed, 0 when none ran (none started, or its setup failed).
	Step int
	// StepStatus is how that step ended, empty when none started. When the last step passed and
	// the scenario did not, its cleanup failed.
	StepStatus StepStatus
	// Duration runs from ScenarioStarted, so it leaves out the wait for a permit.
	Duration time.Duration
	Err      error
}

// SetupFailed says whether it failed or errored before any step ran.
func (r ScenarioResult) SetupFailed() bool {
	return r.failedOrErrored() && r.Step == 0
}

// CleanupFailed says whether it failed or errored after its last step passed.
func (r ScenarioResult) CleanupFailed() bool {
	return r.failedOrErrored() && r.Step > 0 && r.Scenario.Pickle != nil && r.Step == len(r.Scenario.Steps) &&
		r.StepStatus == StepStatusPassed
}

func (r ScenarioResult) failedOrErrored() bool {
	return r.Outcome == OutcomeFailed || r.Outcome == OutcomeErrored
}

type Outcome string

const (
	OutcomePassed  Outcome = "passed"
	OutcomeFailed  Outcome = "failed"
	OutcomeErrored Outcome = "errored"
	OutcomeSkipped Outcome = "skipped"
)

// OutcomeReason says why a scenario got its outcome, when the outcome alone does not. Empty
// when the outcome says it all.
type OutcomeReason string

const (
	OutcomeReasonUndefined OutcomeReason = "undefined"
	OutcomeReasonTimedOut  OutcomeReason = "timed-out"
	OutcomeReasonNoSteps   OutcomeReason = "no-steps"
	OutcomeReasonCancelled OutcomeReason = "cancelled"
	OutcomeReasonDrained   OutcomeReason = "drained"
)

type StepStatus string

const (
	StepStatusPassed    StepStatus = "passed"
	StepStatusFailed    StepStatus = "failed"
	StepStatusSkipped   StepStatus = "skipped"
	StepStatusUndefined StepStatus = "undefined"
	StepStatusPending   StepStatus = "pending"
)
