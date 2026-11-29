package service

import (
	"time"
)

type ExecutionResult struct {
	// Planned is every scenario of the run, as RunStartedEvent lists them.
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
	// Duration runs from ScenarioStartedEvent, so it leaves out the wait for a slot.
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

// State is the state of an execution, a feature, a scenario or a step.
type State string

const (
	StateStarting   State = "STARTING"
	StateRunning    State = "RUNNING"
	StateCancelling State = "CANCELLING"
	StateWaiting    State = "WAITING"
	StatePassed     State = "PASSED"
	StateFailed     State = "FAILED"
	StateErrored    State = "ERRORED"
	StateSkipped    State = "SKIPPED"
	StateCancelled  State = "CANCELLED"
)

var (
	// ExecutionStates are the states an execution can hold; ScenarioStates a scenario's.
	ExecutionStates = []State{StateStarting, StateRunning, StateCancelling, StatePassed, StateFailed, StateErrored, StateCancelled}
	ScenarioStates  = []State{StateWaiting, StateRunning, StatePassed, StateFailed, StateErrored, StateSkipped, StateCancelled}
)

// Finished says the state is final for an execution: PASSED, FAILED, ERRORED or CANCELLED.
func (s State) Finished() bool {
	switch s {
	case StatePassed, StateFailed, StateErrored, StateCancelled:
		return true
	default:
		return false
	}
}

func (s State) failedState() bool {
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

// OutcomeReason says why a scenario got its outcome, when the outcome alone does not. Empty
// when the outcome says it all.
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

// ScenarioCount is how many scenarios are in each state a scenario can hold; it always lists
// all seven.
type ScenarioCount struct {
	Waiting   int `yaml:"WAITING" json:"WAITING"`
	Running   int `yaml:"RUNNING" json:"RUNNING"`
	Passed    int `yaml:"PASSED" json:"PASSED"`
	Failed    int `yaml:"FAILED" json:"FAILED"`
	Errored   int `yaml:"ERRORED" json:"ERRORED"`
	Skipped   int `yaml:"SKIPPED" json:"SKIPPED"`
	Cancelled int `yaml:"CANCELLED" json:"CANCELLED"`
}

func (c ScenarioCount) Total() int {
	return c.Waiting + c.Running + c.Passed + c.Failed + c.Errored + c.Skipped + c.Cancelled
}

// move counts one scenario out of from and into to; an empty from only adds it, and a word
// no scenario holds is ignored.
func (c *ScenarioCount) move(from, to State) {
	if n := c.of(from); n != nil {
		*n--
	}
	if n := c.of(to); n != nil {
		*n++
	}
}

func (c *ScenarioCount) of(s State) *int {
	switch s {
	case StateWaiting:
		return &c.Waiting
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
	case c.Waiting == c.Total():
		return StateWaiting
	case c.Waiting > 0:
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
