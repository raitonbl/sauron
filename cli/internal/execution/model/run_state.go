// Package model holds the data types of the execution module that its services and the modules above share.
package model

import (
	"errors"
	"iter"
	"slices"
	"time"

	sdkstep "github.com/raitonbl/sauron/plugin-sdk/step"
)

// The zero value is a run that has not started. Apply is not safe for concurrent use.
type RunState struct {
	ID, Name, Path string
	// Empty until RunStartedEvent.
	State                                ExecutionState
	Err                                  error
	StartDate, DrainDate, CompletionDate time.Time
	Count                                ScenarioCount
	// In the order written.
	Features []*FeatureState

	scenarios           []*ScenarioState
	scenariosByLocation map[string]*ScenarioState
	scenariosByID       map[string]*ScenarioState
	featuresByID        map[string]*FeatureState
}

type FeatureState struct {
	Feature
	State State
	// Its first scenario's.
	StartDate time.Time
	// Its last scenario's, set while none of its scenarios waits or runs.
	CompletionDate time.Time
	Count          ScenarioCount
	Scenarios      []*ScenarioState
}

type ScenarioState struct {
	Scenario
	State  State
	Reason OutcomeReason
	// An error no step holds (setup, cleanup, no steps); nil when FailedStepIndex's says it all.
	Err error
	// The first FAILED, ERRORED or CANCELLED step; -1 when none.
	FailedStepIndex                        int
	PendingDate, StartDate, CompletionDate time.Time
	Duration                               time.Duration
	TraceID                                string
	Activity                               EngineActivity
	Steps                                  []StepState
}

type StepState struct {
	Index         int
	Line          int64
	Keyword, Text string
	// Empty until it started.
	State     State
	StartDate time.Time
	Duration  time.Duration
	SpanID    string
	Err       error
	// What a check that failed on a mismatch expected and found; empty for any other
	// error.
	Expected, Actual string
	// The latest while it runs; nil once it finished, or when it never waited.
	Progress *StepProgress
}

// Whether its Duration is known: it finished, and was not skipped.
func (s StepState) Ran() bool {
	return s.State.Finished() && s.State != StateSkipped
}

// Its pointers are into the RunState and valid until the next Apply.
type RunChange struct {
	// Set when the run's state, dates or error changed.
	RunChanged    bool
	CountsChanged bool
	// Every scenario on RunStartedEvent, else the one the event is about.
	Scenarios             []*ScenarioState
	ScenarioStatesChanged bool
	Step                  *StepState
	ActivityChanged       bool
}

func (s *RunState) Apply(e Event) RunChange {
	if started, ok := e.(RunStartedEvent); ok {
		return s.runStarted(started)
	}
	if s.State == "" {
		return RunChange{}
	}
	switch e := e.(type) {
	case ScenarioStartedEvent:
		return s.scenarioStarted(e)
	case StepStartedEvent:
		return s.stepStarted(e)
	case StepFinishedEvent:
		return s.stepFinished(e)
	case StepProgressedEvent:
		return s.stepProgressed(e)
	case ScenarioEngineActivityChangedEvent:
		return s.activityChanged(e)
	case ScenarioFinishedEvent:
		return s.scenarioFinished(e)
	case RunDrainingEvent:
		return s.runDraining(e)
	case RunCancellingEvent:
		return s.runCancelling()
	case RunFinishedEvent:
		return s.runFinished(e)
	}
	return RunChange{}
}

func (s *RunState) Feature(id string) *FeatureState {
	return s.featuresByID[id]
}

func (s *RunState) Scenario(id string) *ScenarioState {
	return s.scenariosByID[id]
}

// In the order written.
func (s *RunState) Scenarios() iter.Seq[*ScenarioState] {
	return slices.Values(s.scenarios)
}

func (s *RunState) Draining() bool {
	return !s.DrainDate.IsZero()
}

func (s *RunState) runStarted(e RunStartedEvent) RunChange {
	if s.State != "" {
		return RunChange{}
	}
	s.ID, s.Name, s.Path = e.RunID, e.Name, e.Path
	s.State = ExecutionStateRunning
	s.StartDate = e.At
	for _, f := range e.Features {
		s.Features = append(s.Features, &FeatureState{Feature: f, State: StatePending})
	}
	for _, p := range e.Scenarios {
		s.scenarios = append(s.scenarios, &ScenarioState{Scenario: p, FailedStepIndex: -1, PendingDate: e.At, Steps: p.plannedSteps()})
	}
	s.index()
	for _, sc := range s.scenarios {
		s.setScenarioState(sc, StatePending)
	}
	return RunChange{RunChanged: true, CountsChanged: true, ScenarioStatesChanged: true, Scenarios: s.scenarios}
}

// Builds the lookups Apply finds by and gives each feature its scenarios, from Features and scenarios.
func (s *RunState) index() {
	s.featuresByID = make(map[string]*FeatureState, len(s.Features))
	for _, f := range s.Features {
		s.featuresByID[f.ID] = f
	}
	s.scenariosByLocation = make(map[string]*ScenarioState, len(s.scenarios))
	s.scenariosByID = make(map[string]*ScenarioState, len(s.scenarios))
	for _, sc := range s.scenarios {
		if f := s.featuresByID[sc.FeatureID]; f != nil {
			f.Scenarios = append(f.Scenarios, sc)
		}
		s.scenariosByLocation[sc.Pickle.Location()] = sc
		if sc.Pickle.Pickle != nil {
			s.scenariosByID[sc.Pickle.Id] = sc
		}
	}
}

func (s *RunState) scenarioStarted(e ScenarioStartedEvent) RunChange {
	sc := s.scenarioAt(e.Scenario)
	if sc == nil {
		return RunChange{}
	}
	sc.StartDate = e.At
	sc.TraceID = e.TraceID
	if f := s.featuresByID[sc.FeatureID]; f != nil && f.StartDate.IsZero() {
		f.StartDate = e.At
	}
	s.setScenarioState(sc, StateRunning)
	return RunChange{CountsChanged: true, ScenarioStatesChanged: true, Scenarios: []*ScenarioState{sc}}
}

func (s *RunState) activityChanged(e ScenarioEngineActivityChangedEvent) RunChange {
	sc := s.scenarioAt(e.Scenario)
	if sc == nil {
		return RunChange{}
	}
	sc.Activity = e.Activity
	return RunChange{ActivityChanged: true, Scenarios: []*ScenarioState{sc}}
}

func (s *RunState) runDraining(e RunDrainingEvent) RunChange {
	if s.finished() || !s.DrainDate.IsZero() {
		return RunChange{}
	}
	s.DrainDate = e.At
	return RunChange{RunChanged: true}
}

func (s *RunState) runCancelling() RunChange {
	if s.State != ExecutionStateRunning {
		return RunChange{}
	}
	s.State = ExecutionStateCancelling
	return RunChange{RunChanged: true}
}

func (s *RunState) stepStarted(e StepStartedEvent) RunChange {
	sc, step := s.stepAt(e.Scenario, e.Index)
	// godog still starts the steps it then skips.
	if step == nil || sc.hasNonPassedStep() {
		return RunChange{}
	}
	step.State = StateRunning
	step.StartDate = e.At
	step.SpanID = e.SpanID
	return RunChange{Scenarios: []*ScenarioState{sc}, Step: step}
}

// A plugin's progress may arrive once its step finished: only a running step takes it.
func (s *RunState) stepProgressed(e StepProgressedEvent) RunChange {
	sc := s.scenarioAt(e.Scenario)
	if sc == nil {
		return RunChange{}
	}
	for i := range sc.Steps {
		if step := &sc.Steps[i]; step.State == StateRunning {
			progress := e.Progress
			step.Progress = &progress
			return RunChange{Scenarios: []*ScenarioState{sc}, Step: step}
		}
	}
	return RunChange{}
}

func (s *RunState) stepFinished(e StepFinishedEvent) RunChange {
	sc, step := s.stepAt(e.Scenario, e.Index)
	if step == nil {
		return RunChange{}
	}
	step.State = State(e.Status)
	step.Err = e.Err
	step.Progress = nil
	if mismatch, ok := errors.AsType[*sdkstep.MismatchError](e.Err); ok {
		step.Expected, step.Actual = mismatch.Expected, mismatch.Actual
	}
	switch {
	case step.State == StateSkipped:
		step.StartDate, step.Duration, step.SpanID = time.Time{}, 0, ""
	case !step.StartDate.IsZero():
		step.Duration = e.At.Sub(step.StartDate)
	}
	if sc.FailedStepIndex < 0 && step.State.failedErroredOrCancelled() {
		sc.FailedStepIndex = step.Index
	}
	return RunChange{Scenarios: []*ScenarioState{sc}, Step: step}
}

func (s *RunState) scenarioFinished(e ScenarioFinishedEvent) RunChange {
	sc := s.scenarioAt(e.Result.Scenario)
	if sc == nil {
		return RunChange{}
	}
	sc.Reason = e.Result.Reason
	sc.CompletionDate = e.At
	sc.Duration = e.Result.Duration
	to := State(e.Result.Outcome)
	sc.Err = nil
	if to.failedErroredOrCancelled() && e.Result.Err != nil &&
		(sc.FailedStepIndex < 0 || !s.sameText(sc.Steps[sc.FailedStepIndex].Err, e.Result.Err)) {
		sc.Err = e.Result.Err
	}
	s.setScenarioState(sc, to)
	return RunChange{CountsChanged: true, ScenarioStatesChanged: true, Scenarios: []*ScenarioState{sc}}
}

func (s *RunState) runFinished(e RunFinishedEvent) RunChange {
	if s.finished() {
		return RunChange{}
	}
	s.CompletionDate = e.At
	s.Err = e.Err
	switch {
	case s.State == ExecutionStateCancelling:
		s.State = ExecutionStateStopped
	case e.Err != nil:
		s.State = ExecutionStateErrored
	case s.Count.Passed == s.Count.Total():
		s.State = ExecutionStateComplete
	default:
		s.State = ExecutionStateFailed
	}
	return RunChange{RunChanged: true}
}

func (s *RunState) finished() bool {
	return s.State != ExecutionStateRunning && s.State != ExecutionStateCancelling
}

// Finds the plan's scenario by location: godog's pickle ids are not the plan's.
func (s *RunState) scenarioAt(sc SourcedPickle) *ScenarioState {
	return s.scenariosByLocation[sc.Location()]
}

func (s *RunState) stepAt(sc SourcedPickle, index int) (*ScenarioState, *StepState) {
	state := s.scenarioAt(sc)
	if state == nil || index < 0 || index >= len(state.Steps) {
		return nil, nil
	}
	return state, &state.Steps[index]
}

// Also moves the run's and the feature's counts and recomputes the feature's state and completion date.
func (s *RunState) setScenarioState(sc *ScenarioState, to State) {
	from := sc.State
	sc.State = to
	s.Count.move(from, to)
	f := s.featuresByID[sc.FeatureID]
	if f == nil {
		return
	}
	f.Count.move(from, to)
	f.State = f.Count.featureState()
	f.CompletionDate = time.Time{}
	if f.Count.Pending == 0 && f.Count.Running == 0 {
		f.CompletionDate = sc.CompletionDate
	}
}

func (s *RunState) sameText(a, b error) bool {
	return a != nil && b != nil && a.Error() == b.Error()
}

func (s *ScenarioState) hasNonPassedStep() bool {
	for _, step := range s.Steps {
		if step.State.Finished() && step.State != StatePassed {
			return true
		}
	}
	return false
}

func (s *ScenarioState) Tags() []string {
	if s.Pickle.Pickle == nil || len(s.Pickle.Tags) == 0 {
		return nil
	}
	tags := make([]string, 0, len(s.Pickle.Tags))
	for _, t := range s.Pickle.Tags {
		tags = append(tags, t.Name)
	}
	return tags
}

// -1 when no step is running.
func (s *ScenarioState) RunningStepIndex() int {
	for i, step := range s.Steps {
		if step.State == StateRunning {
			return i
		}
	}
	return -1
}

func (s *ScenarioState) FinishedStepCount() int {
	n := 0
	for _, step := range s.Steps {
		if step.State.Finished() {
			n++
		}
	}
	return n
}

// Whether it failed or errored and no step ran.
func (s *ScenarioState) SetupFailed() bool {
	if !s.failedOrErrored() {
		return false
	}
	for _, step := range s.Steps {
		if step.State != "" && step.State != StateSkipped {
			return false
		}
	}
	return true
}

// Whether it failed or errored and its last step PASSED.
func (s *ScenarioState) CleanupFailed() bool {
	return s.failedOrErrored() && len(s.Steps) > 0 && s.Steps[len(s.Steps)-1].State == StatePassed
}

func (s *ScenarioState) failedOrErrored() bool {
	return s.State == StateFailed || s.State == StateErrored
}
