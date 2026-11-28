package service

import (
	"time"
)

// Event is sealed: the events are the types of this file that implement it.
type Event interface {
	event()
}

// StepIndexAttribute is the step span's attribute holding the step's 0-based index.
const StepIndexAttribute = "sauron.step.index"

// RunStarted's Path is the plan's path made absolute; Features and Scenarios are in the order
// written.
type RunStarted struct {
	RunID     string
	Name      string
	Path      string
	At        time.Time
	Features  []PlannedFeature
	Scenarios []PlannedScenario
}

// ScenarioWaiting is sent by the run, before any of them starts, for each scenario of the first
// suite that waits for its permits and of every suite behind it, stepless ones included. The
// groups are admitted first, so the ungrouped suite's scenarios wait too when no permit is left.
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
// SpanID is the step span's hex id, "" without a span.
type StepStarted struct {
	Scenario Scenario
	Index    int
	SpanID   string
	At       time.Time
}

type StepFinished struct {
	Scenario Scenario
	Index    int
	Status   StepStatus
	Err      error
	At       time.Time
}

// ScenarioFactsChanged is sent between a step's StepStarted and StepFinished when the step
// changed the scenario's engine facts. Facts is all that is known so far, never a delta.
type ScenarioFactsChanged struct {
	Scenario Scenario
	Facts    ScenarioFacts
	At       time.Time
}

// ScenarioFacts are where a scenario ran in the engine. GitEvent is "push" or "merge_request",
// "" before the first; MergeRequestID is 0 when there is no merge request. Workflows is every
// run the scenario started or found, in order, each once.
type ScenarioFacts struct {
	Branch          string
	Commit          string
	MergeRequestID  int64
	MergeRequestURL string
	GitEvent        string
	GitEventAt      time.Time
	Workflows       []WorkflowRun
}

type WorkflowRun struct {
	ID  string
	URL string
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

// RunCancelling comes once, when the run's ctx is cancelled before the run finished.
type RunCancelling struct {
	At time.Time
}

type RunFinished struct {
	Err error
	At  time.Time
}

func (RunStarted) event()           {}
func (ScenarioWaiting) event()      {}
func (ScenarioStarted) event()      {}
func (StepStarted) event()          {}
func (StepFinished) event()         {}
func (ScenarioFactsChanged) event() {}
func (ScenarioFinished) event()     {}
func (RunDraining) event()          {}
func (RunCancelling) event()        {}
func (RunFinished) event()          {}

// Monitor is told of a run's events. The execution service delivers one event at a time,
// each scenario's in order, and waits for Notify to return.
type Monitor interface {
	Notify(e Event)
}

type MonitorFunc func(e Event)

func (f MonitorFunc) Notify(e Event) {
	f(e)
}
