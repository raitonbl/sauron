package service

import (
	"time"
)

// Sealed: the events are the types of this file that implement it.
type Event interface {
	event()
}

// Path is absolute; Features and Scenarios are in the order written.
type RunStartedEvent struct {
	RunID     string
	Name      string
	Path      string
	At        time.Time
	Features  []Feature
	Scenarios []Scenario
}

type ScenarioStartedEvent struct {
	Scenario SourcedPickle
	TraceID  string
	At       time.Time
}

// Step events come for every step once the scenario started, those godog skips after a failure included.
// Index is 0-based; SpanID is "" without a span.
type StepStartedEvent struct {
	Scenario SourcedPickle
	Index    int
	SpanID   string
	At       time.Time
}

type StepFinishedEvent struct {
	Scenario SourcedPickle
	Index    int
	Status   StepStatus
	Err      error
	At       time.Time
}

// Sent between a step's StepStartedEvent and StepFinishedEvent. Activity is all that is known so far, never a delta.
type ScenarioEngineActivityChangedEvent struct {
	Scenario SourcedPickle
	Activity EngineActivity
	At       time.Time
}

// Sent while the scenario's running step waits on an outside service, once each time it looks.
type StepProgressedEvent struct {
	Scenario SourcedPickle
	Progress StepProgress
}

// Message says what the step waits for; Attempt is how many times it has looked, from 1.
type StepProgress struct {
	Message string
	Attempt int
}

// GitEvent is "push" or "merge_request", "" before the first; MergeRequestID is 0 without a merge request.
// Workflows holds every run the scenario started or found, once each, in order.
type EngineActivity struct {
	Branch string
	Commit string
	// Set only for the commit Sauron made: its message's first line, and its page on the host.
	CommitMessage   string
	CommitURL       string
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

// Published once per planned scenario, after its cleanup, whether or not it started.
type ScenarioFinishedEvent struct {
	Result ScenarioResult
	At     time.Time
}

type RunDrainingEvent struct {
	At time.Time
}

type RunCancellingEvent struct {
	At time.Time
}

type RunFinishedEvent struct {
	Err error
	At  time.Time
}

// Group, here and on GroupFinishedEvent, is "" for the ungrouped rest.
type GroupStartedEvent struct {
	Group string
	At    time.Time
}

type GroupFinishedEvent struct {
	Group string
	At    time.Time
}

// At is the first scenario's ScenarioStartedEvent's.
type FeatureStartedEvent struct {
	FeatureID string
	At        time.Time
}

// At is the last scenario's ScenarioFinishedEvent's.
type FeatureFinishedEvent struct {
	FeatureID string
	At        time.Time
}

func (RunStartedEvent) event()                    {}
func (ScenarioStartedEvent) event()               {}
func (StepStartedEvent) event()                   {}
func (StepFinishedEvent) event()                  {}
func (StepProgressedEvent) event()                {}
func (ScenarioEngineActivityChangedEvent) event() {}
func (ScenarioFinishedEvent) event()              {}
func (RunDrainingEvent) event()                   {}
func (RunCancellingEvent) event()                 {}
func (RunFinishedEvent) event()                   {}
func (GroupStartedEvent) event()                  {}
func (GroupFinishedEvent) event()                 {}
func (FeatureStartedEvent) event()                {}
func (FeatureFinishedEvent) event()               {}
