package model

import (
	"time"
)

type ScenarioResult struct {
	Scenario SourcedPickle
	Outcome  Outcome
	Reason   OutcomeReason
	// Runs from ScenarioStartedEvent, so it leaves out the wait for a slot.
	Duration time.Duration
	Err      error
}

type ExecutionState string

const (
	ExecutionStateStarting   ExecutionState = "STARTING"
	ExecutionStateRunning    ExecutionState = "RUNNING"
	ExecutionStateCancelling ExecutionState = "CANCELLING"
	ExecutionStateComplete   ExecutionState = "COMPLETE"
	ExecutionStateFailed     ExecutionState = "FAILED"
	ExecutionStateErrored    ExecutionState = "ERRORED"
	ExecutionStateStopped    ExecutionState = "STOPPED"
)

// Why an execution is ERRORED; empty in any other state, and for one errored before the code was recorded.
type ExecutionErrorCode string

const (
	ExecutionErrorCodeInterrupted ExecutionErrorCode = "INTERRUPTED"
	ExecutionErrorCodeNotStarted  ExecutionErrorCode = "NOT_STARTED"
	ExecutionErrorCodeProject     ExecutionErrorCode = "PROJECT"
	ExecutionErrorCodeInternal    ExecutionErrorCode = "INTERNAL"
)

// A scenario's state, which its feature and its steps also hold; a step is never PENDING.
type State string

const (
	StatePending   State = "PENDING"
	StateRunning   State = "RUNNING"
	StatePassed    State = "PASSED"
	StateFailed    State = "FAILED"
	StateErrored   State = "ERRORED"
	StateSkipped   State = "SKIPPED"
	StateCancelled State = "CANCELLED"
)

var (
	ExecutionStates = []ExecutionState{ExecutionStateStarting, ExecutionStateRunning, ExecutionStateCancelling, ExecutionStateComplete, ExecutionStateFailed, ExecutionStateErrored, ExecutionStateStopped}
	ScenarioStates  = []State{StatePending, StateRunning, StatePassed, StateFailed, StateErrored, StateSkipped, StateCancelled}
)

// Reports an execution's end: COMPLETE, FAILED, ERRORED or STOPPED.
func (s ExecutionState) Finished() bool {
	switch s {
	case ExecutionStateComplete, ExecutionStateFailed, ExecutionStateErrored, ExecutionStateStopped:
		return true
	default:
		return false
	}
}

// Whether a scenario or a step has ended: neither waiting nor running.
func (s State) Finished() bool {
	return s != "" && s != StatePending && s != StateRunning
}

func (s State) failedErroredOrCancelled() bool {
	return s == StateFailed || s == StateErrored || s == StateCancelled
}

type Outcome string

const (
	OutcomePassed    = Outcome(StatePassed)
	OutcomeFailed    = Outcome(StateFailed)
	OutcomeErrored   = Outcome(StateErrored)
	OutcomeSkipped   = Outcome(StateSkipped)
	OutcomeCancelled = Outcome(StateCancelled)
)

// Empty when the outcome says it all.
type OutcomeReason string

const (
	OutcomeReasonUndefined OutcomeReason = "UNDEFINED"
	OutcomeReasonTimedOut  OutcomeReason = "TIMED-OUT"
	OutcomeReasonNoSteps   OutcomeReason = "NO-STEPS"
	OutcomeReasonDrained   OutcomeReason = "DRAINED"
)

type StepStatus string

const (
	StepStatusPassed    = StepStatus(StatePassed)
	StepStatusFailed    = StepStatus(StateFailed)
	StepStatusErrored   = StepStatus(StateErrored)
	StepStatusSkipped   = StepStatus(StateSkipped)
	StepStatusCancelled = StepStatus(StateCancelled)
)

// Always lists all seven states a scenario can hold.
type ScenarioCount struct {
	Pending   int `yaml:"PENDING" json:"PENDING"`
	Running   int `yaml:"RUNNING" json:"RUNNING"`
	Passed    int `yaml:"PASSED" json:"PASSED"`
	Failed    int `yaml:"FAILED" json:"FAILED"`
	Errored   int `yaml:"ERRORED" json:"ERRORED"`
	Skipped   int `yaml:"SKIPPED" json:"SKIPPED"`
	Cancelled int `yaml:"CANCELLED" json:"CANCELLED"`
}

func (c ScenarioCount) Total() int {
	return c.Pending + c.Running + c.Passed + c.Failed + c.Errored + c.Skipped + c.Cancelled
}

// An empty from only adds; a state no scenario holds is ignored.
func (c *ScenarioCount) move(from, to State) {
	if n := c.counterOf(from); n != nil {
		*n--
	}
	if n := c.counterOf(to); n != nil {
		*n++
	}
}

func (c *ScenarioCount) counterOf(s State) *int {
	switch s {
	case StatePending:
		return &c.Pending
	case StateRunning:
		return &c.Running
	case StatePassed:
		return &c.Passed
	case StateFailed:
		return &c.Failed
	case StateErrored:
		return &c.Errored
	case StateSkipped:
		return &c.Skipped
	case StateCancelled:
		return &c.Cancelled
	default:
		return nil
	}
}

func (c ScenarioCount) featureState() State {
	switch {
	case c.Running > 0:
		return StateRunning
	case c.Pending == c.Total():
		return StatePending
	case c.Pending > 0:
		return StateRunning
	case c.Failed > 0:
		return StateFailed
	case c.Errored > 0:
		return StateErrored
	case c.Cancelled > 0:
		return StateCancelled
	case c.Skipped > 0:
		return StateSkipped
	default:
		return StatePassed
	}
}
