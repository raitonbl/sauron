package service

import (
	"time"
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

// Monitor is told of a run's events. The execution service delivers one event at a time,
// each scenario's in order, and waits for Notify to return.
type Monitor interface {
	Notify(e Event)
}

type MonitorFunc func(e Event)

func (f MonitorFunc) Notify(e Event) {
	f(e)
}
