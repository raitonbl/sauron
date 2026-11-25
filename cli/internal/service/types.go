package service

import (
	"fmt"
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
	if s.Pickle == nil || s.Pickle.Location == nil {
		return 0
	}
	return s.Pickle.Location.Line
}

// Location is the scenario's "path:line". It is also what finds the same scenario in the plan
// and in a suite: godog parses the files again, so their pickle ids differ.
func (s Scenario) Location() string {
	return fmt.Sprintf("%s:%d", s.Source.Path, s.Line())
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
	// Keywords are its steps' keywords as written, in order.
	Keywords []string
}

// StepText is the step at index with its keyword as written, "" when it has no such step.
func (p PlannedScenario) StepText(index int) string {
	if p.Scenario.Pickle == nil || index < 0 || index >= len(p.Scenario.Steps) {
		return ""
	}
	text := p.Scenario.Steps[index].Text
	if index < len(p.Keywords) && p.Keywords[index] != "" {
		text = p.Keywords[index] + " " + text
	}
	return text
}

// ScenarioWaiting is sent by the run, before any of them starts, for each scenario of the first
// suite that waits for its permits and of every suite behind it, stepless ones included. The
// ungrouped suite is admitted first, while every permit is free, so only groups' scenarios wait.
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
