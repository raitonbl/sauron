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

// RunStartedEvent's Path is the plan's path made absolute; Features and Scenarios are in the order
// written.
type RunStartedEvent struct {
	RunID     string
	Name      string
	Path      string
	At        time.Time
	Features  []PlannedFeature
	Scenarios []PlannedScenario
}

type ScenarioStartedEvent struct {
	Scenario Scenario
	TraceID  string
	At       time.Time
}

// StepStartedEvent and StepFinishedEvent come for every step after the scenario started, those
// skipped after a failure included. Index is 0-based. SpanID is the step span's hex id, "" without
// a span.
type StepStartedEvent struct {
	Scenario Scenario
	Index    int
	SpanID   string
	At       time.Time
}

type StepFinishedEvent struct {
	Scenario Scenario
	Index    int
	Status   StepStatus
	Err      error
	At       time.Time
}

// ScenarioEngineActivityChangedEvent is sent between a step's StepStartedEvent and
// StepFinishedEvent when the step changed the scenario's EngineActivity. Activity is all that
// is known so far, never a delta.
type ScenarioEngineActivityChangedEvent struct {
	Scenario Scenario
	Activity EngineActivity
	At       time.Time
}

// EngineActivity's GitEvent is "push" or "merge_request", "" before the first; MergeRequestID is 0
// when there is no merge request. Workflows is every run the scenario started or found, in order,
// each once.
type EngineActivity struct {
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

// ScenarioFinishedEvent comes once for every planned scenario, after its cleanup, whether or not
// it started.
type ScenarioFinishedEvent struct {
	Result ScenarioResult
	At     time.Time
}

type RunDrainingEvent struct {
	At time.Time
}

// RunCancellingEvent comes once, when the run's ctx is cancelled before the run finished.
type RunCancellingEvent struct {
	At time.Time
}

type RunFinishedEvent struct {
	Err error
	At  time.Time
}

// GroupStartedEvent and GroupFinishedEvent's Group is "" for the ungrouped rest.
type GroupStartedEvent struct {
	Group string
	At    time.Time
}

type GroupFinishedEvent struct {
	Group string
	At    time.Time
}

// FeatureStartedEvent's At is its first scenario's ScenarioStartedEvent's.
type FeatureStartedEvent struct {
	FeatureID string
	At        time.Time
}

// FeatureFinishedEvent's At is its last scenario's ScenarioFinishedEvent's.
type FeatureFinishedEvent struct {
	FeatureID string
	At        time.Time
}

func (RunStartedEvent) event()                    {}
func (ScenarioStartedEvent) event()               {}
func (StepStartedEvent) event()                   {}
func (StepFinishedEvent) event()                  {}
func (ScenarioEngineActivityChangedEvent) event() {}
func (ScenarioFinishedEvent) event()              {}
func (RunDrainingEvent) event()                   {}
func (RunCancellingEvent) event()                 {}
func (RunFinishedEvent) event()                   {}
func (GroupStartedEvent) event()                  {}
func (GroupFinishedEvent) event()                 {}
func (FeatureStartedEvent) event()                {}
func (FeatureFinishedEvent) event()               {}

// Monitor is told of a run's events. The execution service delivers one event at a time,
// each scenario's in order, and waits for Notify to return.
type Monitor interface {
	Notify(e Event)
}

type MonitorFunc func(e Event)

func (f MonitorFunc) Notify(e Event) {
	f(e)
}
