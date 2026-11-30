package service

import (
	"time"
)

// Event is sealed: the events are the types of this file that implement it.
type Event interface {
	event()
}

// RunStartedEvent's Path is the plan's path made absolute; Features and Scenarios are in the order
// written.
type RunStartedEvent struct {
	RunID     string
	Name      string
	Path      string
	At        time.Time
	Features  []Feature
	Scenarios []Scenario
}

type ScenarioStartedEvent struct {
	Scenario Pickle
	TraceID  string
	At       time.Time
}

// StepStartedEvent and StepFinishedEvent come for every step after the scenario started, those
// skipped after a failure included. Index is 0-based. SpanID is the step span's hex id, "" without
// a span.
type StepStartedEvent struct {
	Scenario Pickle
	Index    int
	SpanID   string
	At       time.Time
}

type StepFinishedEvent struct {
	Scenario Pickle
	Index    int
	Status   StepStatus
	Err      error
	At       time.Time
}

// ScenarioEngineActivityChangedEvent is sent between a step's StepStartedEvent and
// StepFinishedEvent when the step changed the scenario's EngineActivity. Activity is all that
// is known so far, never a delta.
type ScenarioEngineActivityChangedEvent struct {
	Scenario Pickle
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
