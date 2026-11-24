package service

import (
	"time"

	messages "github.com/cucumber/messages/go/v34"
)

// GroupTagPrefix starts the tag that puts a scenario in a group: @sauron_group_<name>.
const GroupTagPrefix = "@sauron_group_"

type Source struct {
	Path string
	// Book is empty for a feature file given directly.
	Book string
}

type Feature struct {
	Source   Source
	Contents []byte
	Pickles  []*messages.Pickle
	// Groups is the group of each grouped pickle, by pickle id.
	Groups map[string]string
	// Keywords is each pickle step's keyword as written, And and But included, by step id.
	Keywords map[string]string
}

// GroupOf is "" for a pickle in no group.
func (f Feature) GroupOf(p *messages.Pickle) string {
	return f.Groups[p.Id]
}

func (f Feature) KeywordOf(s *messages.PickleStep) string {
	return f.Keywords[s.Id]
}

type Scenario struct {
	Source Source
	*messages.Pickle
}

func (s Scenario) Line() int64 {
	if s.Pickle == nil || s.Location == nil {
		return 0
	}
	return s.Location.Line
}

type ExecutionPlan struct {
	Path string
	// ReportDir is where the run's report is written: absent, it is made; not empty, the run
	// is refused. Empty writes no report.
	ReportDir string
	// Monitor may be nil.
	Monitor Monitor
	// Drain, once closed, admits no further scenario and lets the running ones finish. Nil
	// never drains.
	Drain <-chan struct{}
}

type ExecutionResult struct {
	// Planned is every scenario of the run, as RunStarted lists them.
	Planned  []PlannedScenario
	Features []FeatureResult
}

func (r *ExecutionResult) Passed() bool {
	for _, u := range r.Features {
		if !u.Passed() {
			return false
		}
	}
	return true
}

type FeatureResult struct {
	Source    Source
	Scenarios []ScenarioResult
}

func (u FeatureResult) Passed() bool {
	for _, s := range u.Scenarios {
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
	// StepStatus is how that step ended, zero when none started. When the last step passed and
	// the scenario did not, its cleanup failed.
	StepStatus StepStatus
	// Duration runs from ScenarioStarted, so it leaves out the wait for a permit.
	Duration time.Duration
	Err      error
}

type Outcome int

const (
	OutcomePassed Outcome = iota + 1
	OutcomeFailed
	OutcomeErrored
	OutcomeSkipped
)

func (o Outcome) String() string {
	switch o {
	case OutcomePassed:
		return "passed"
	case OutcomeFailed:
		return "failed"
	case OutcomeErrored:
		return "errored"
	case OutcomeSkipped:
		return "skipped"
	default:
		return "unknown"
	}
}

// OutcomeReason says why a scenario got its outcome, when the outcome alone does not.
type OutcomeReason int

const (
	OutcomeReasonNone OutcomeReason = iota
	OutcomeReasonUndefined
	OutcomeReasonTimedOut
	OutcomeReasonNoSteps
	OutcomeReasonCancelled
	OutcomeReasonDrained
)

type StepStatus int

const (
	StepStatusPassed StepStatus = iota + 1
	StepStatusFailed
	StepStatusSkipped
	StepStatusUndefined
	StepStatusPending
)

// Event is sealed: the events are the types of this file that implement it.
type Event interface {
	event()
}

type RunStarted struct {
	RunID     string
	At        time.Time
	Scenarios []PlannedScenario
}

type PlannedScenario struct {
	Scenario Scenario
	Group    string
	Steps    int
	// Keywords are its steps' keywords as written, in order.
	Keywords []string
}

// ScenarioWaiting is sent only by a scenario that waits for a permit of its own: a group's
// scenarios never do.
type ScenarioWaiting struct {
	Scenario Scenario
	At       time.Time
}

type ScenarioStarted struct {
	Scenario Scenario
	TraceID  string
	At       time.Time
}

// StepStarted and StepFinished come for every step after the scenario started, those skipped
// after a failure included. Index is 0-based.
type StepStarted struct {
	Scenario Scenario
	Index    int
	At       time.Time
}

type StepFinished struct {
	Scenario Scenario
	Index    int
	Status   StepStatus
	Err      error
	At       time.Time
}

// ScenarioFinished comes once for every planned scenario, after its cleanup, whether or not
// it started.
type ScenarioFinished struct {
	Result ScenarioResult
	At     time.Time
}

type RunDraining struct {
	At time.Time
}

type RunFinished struct {
	Err error
	At  time.Time
}

func (RunStarted) event()       {}
func (ScenarioWaiting) event()  {}
func (ScenarioStarted) event()  {}
func (StepStarted) event()      {}
func (StepFinished) event()     {}
func (ScenarioFinished) event() {}
func (RunDraining) event()      {}
func (RunFinished) event()      {}
