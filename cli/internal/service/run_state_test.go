package service

import (
	"errors"
	"testing"
	"time"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	runULID = "01JD0000000000000000000RUN"
	f1ULID  = "01JD00000000000000000000F1"
	f2ULID  = "01JD00000000000000000000F2"
	aULID   = "01JD000000000000000000000A"
	bULID   = "01JD000000000000000000000B"
	cULID   = "01JD000000000000000000000C"
)

var t0 = time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)

func at(seconds int) time.Time {
	return t0.Add(time.Duration(seconds) * time.Second)
}

func plannedScenario(id, featureID, path string, line int64, steps ...string) PlannedScenario {
	pickle := &messages.Pickle{Id: id, Name: id, Location: &messages.Location{Line: line}, Tags: []*messages.PickleTag{{Name: "@smoke"}}}
	p := PlannedScenario{Scenario: Scenario{Source: Source{Path: path}, Pickle: pickle}, FeatureID: featureID}
	for i, text := range steps {
		pickle.Steps = append(pickle.Steps, &messages.PickleStep{Text: text})
		p.Keywords = append(p.Keywords, "Given")
		p.Lines = append(p.Lines, line+int64(i)+1)
	}
	return p
}

var (
	planA = plannedScenario(aULID, f1ULID, "/c/f1.feature", 3, "a one", "a two")
	planB = plannedScenario(bULID, f1ULID, "/c/f1.feature", 7, "b one")
	planC = plannedScenario(cULID, f2ULID, "/c/f2.feature", 3)
)

func runStarted() RunStarted {
	return RunStarted{
		RunID: runULID, Name: "nightly", Path: "/c", At: at(0),
		Features: []PlannedFeature{
			{ID: f1ULID, Name: "F1", Source: Source{Path: "/c/f1.feature"}},
			{ID: f2ULID, Name: "F2", Source: Source{Path: "/c/f2.feature"}},
		},
		Scenarios: []PlannedScenario{planA, planB, planC},
	}
}

// foreign is the scenario as godog sees it: the same location under another pickle id.
func foreign(p PlannedScenario) Scenario {
	return Scenario{Source: p.Scenario.Source, Pickle: &messages.Pickle{Id: "7", Location: &messages.Location{Line: p.Scenario.Line()}}}
}

func started(p PlannedScenario, s int) ScenarioStarted {
	return ScenarioStarted{Scenario: foreign(p), TraceID: "trace-" + p.Scenario.Id, At: at(s)}
}

func stepStarted(p PlannedScenario, i, s int) StepStarted {
	return StepStarted{Scenario: foreign(p), Index: i, SpanID: "span", At: at(s)}
}

func stepFinished(p PlannedScenario, i int, status StepStatus, err error, s int) StepFinished {
	return StepFinished{Scenario: foreign(p), Index: i, Status: status, Err: err, At: at(s)}
}

func finished(p PlannedScenario, o Outcome, err error, s int) ScenarioFinished {
	return ScenarioFinished{Result: ScenarioResult{Scenario: foreign(p), Outcome: o, Err: err, Duration: time.Second}, At: at(s)}
}

// changeShape is a RunChange with its pointers named by the scenarios' ids and the step's index.
type changeShape struct {
	Execution, Counts, ScenarioState, Facts bool
	Scenarios                               []string
	Step                                    int // -1 when none
}

func shapeOf(c RunChange) changeShape {
	s := changeShape{Execution: c.Execution, Counts: c.Counts, ScenarioState: c.ScenarioState, Facts: c.Facts, Step: -1}
	for _, sc := range c.Scenarios {
		s.Scenarios = append(s.Scenarios, sc.Scenario.Id)
	}
	if c.Step != nil {
		s.Step = c.Step.Index
	}
	return s
}

var zeroShape = changeShape{Step: -1}

func TestRunStateApply(t *testing.T) {
	stepErr := errors.New("step: boom")
	cleanupErr := errors.New("cleanup: boom")
	facts := ScenarioFacts{Branch: "main", Workflows: []WorkflowRun{{ID: "1"}}}
	tests := []struct {
		name   string
		given  []Event
		when   Event
		want   changeShape
		assert func(t *testing.T, s *RunState)
	}{
		{
			name: "RunStarted: the run, its features and scenarios wait",
			when: runStarted(),
			want: changeShape{Execution: true, Counts: true, ScenarioState: true, Scenarios: []string{aULID, bULID, cULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateRunning, s.State)
				assert.Equal(t, runULID, s.ID)
				assert.Equal(t, "nightly", s.Name)
				assert.Equal(t, "/c", s.Path)
				assert.Equal(t, at(0), s.StartDate)
				assert.Equal(t, ScenarioCount{Waiting: 3}, s.Count)
				require.Len(t, s.Features, 2)
				assert.Equal(t, StateWaiting, s.Features[0].State)
				assert.Equal(t, ScenarioCount{Waiting: 2}, s.Features[0].Count)
				assert.Equal(t, ScenarioCount{Waiting: 1}, s.Features[1].Count)
				for sc := range s.Scenarios() {
					assert.Equal(t, StateWaiting, sc.State)
					assert.Equal(t, at(0), sc.WaitingDate)
					assert.Equal(t, -1, sc.FailedStep)
				}
				a := s.Features[0].Scenarios[0]
				assert.Equal(t, []StepState{
					{Index: 0, Line: 4, Keyword: "Given", Text: "a one"},
					{Index: 1, Line: 5, Keyword: "Given", Text: "a two"},
				}, a.Steps)
				assert.Equal(t, []string{"@smoke"}, a.Tags())
				assert.Empty(t, s.Features[1].Scenarios[0].Steps)
			},
		},
		{
			name:  "ScenarioWaiting dates the wait and changes no state",
			given: []Event{runStarted()},
			when:  ScenarioWaiting{Scenario: foreign(planB), At: at(2)},
			want:  changeShape{Scenarios: []string{bULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, at(2), s.Features[0].Scenarios[1].WaitingDate)
				assert.Equal(t, StateWaiting, s.Features[0].Scenarios[1].State)
			},
		},
		{
			name:  "ScenarioStarted runs the scenario and its feature",
			given: []Event{runStarted()},
			when:  started(planA, 1),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				a := s.Features[0].Scenarios[0]
				assert.Equal(t, StateRunning, a.State)
				assert.Equal(t, at(1), a.StartDate)
				assert.Equal(t, "trace-"+aULID, a.TraceID)
				assert.Equal(t, ScenarioCount{Waiting: 2, Running: 1}, s.Count)
				assert.Equal(t, ScenarioCount{Waiting: 1, Running: 1}, s.Features[0].Count)
				assert.Equal(t, StateRunning, s.Features[0].State)
				assert.Equal(t, at(1), s.Features[0].StartDate)
			},
		},
		{
			name:  "StepStarted runs the step",
			given: []Event{runStarted(), started(planA, 1)},
			when:  stepStarted(planA, 0, 2),
			want:  changeShape{Scenarios: []string{aULID}, Step: 0},
			assert: func(t *testing.T, s *RunState) {
				a := s.Features[0].Scenarios[0]
				assert.Equal(t, StateRunning, a.Steps[0].State)
				assert.Equal(t, at(2), a.Steps[0].StartDate)
				assert.Equal(t, "span", a.Steps[0].SpanID)
				assert.Equal(t, 0, a.CurrentStep())
				assert.Equal(t, 0, a.FinishedStepCount())
			},
		},
		{
			name:  "StepFinished ends the step",
			given: []Event{runStarted(), started(planA, 1), stepStarted(planA, 0, 2)},
			when:  stepFinished(planA, 0, StepStatusPassed, nil, 5),
			want:  changeShape{Scenarios: []string{aULID}, Step: 0},
			assert: func(t *testing.T, s *RunState) {
				a := s.Features[0].Scenarios[0]
				assert.Equal(t, StatePassed, a.Steps[0].State)
				assert.Equal(t, 3*time.Second, a.Steps[0].Duration)
				assert.Equal(t, -1, a.FailedStep)
				assert.Equal(t, -1, a.CurrentStep())
				assert.Equal(t, 1, a.FinishedStepCount())
			},
		},
		{
			name:  "StepFinished not passed sets the failed step",
			given: []Event{runStarted(), started(planA, 1), stepStarted(planA, 0, 2)},
			when:  stepFinished(planA, 0, StepStatusErrored, stepErr, 3),
			want:  changeShape{Scenarios: []string{aULID}, Step: 0},
			assert: func(t *testing.T, s *RunState) {
				a := s.Features[0].Scenarios[0]
				assert.Equal(t, StateErrored, a.Steps[0].State)
				assert.Equal(t, stepErr, a.Steps[0].Err)
				assert.Equal(t, 0, a.FailedStep)
			},
		},
		{
			name:  "ScenarioFactsChanged replaces the facts",
			given: []Event{runStarted(), started(planA, 1), ScenarioFactsChanged{Scenario: foreign(planA), Facts: ScenarioFacts{Branch: "old"}}},
			when:  ScenarioFactsChanged{Scenario: foreign(planA), Facts: facts, At: at(2)},
			want:  changeShape{Facts: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, facts, s.Features[0].Scenarios[0].Facts)
			},
		},
		{
			name:  "ScenarioFinished ends the scenario and moves the counts",
			given: []Event{runStarted(), started(planB, 1), stepStarted(planB, 0, 1), stepFinished(planB, 0, StepStatusPassed, nil, 2)},
			when:  finished(planB, OutcomePassed, nil, 3),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{bULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				b := s.Features[0].Scenarios[1]
				assert.Equal(t, StatePassed, b.State)
				assert.Equal(t, at(3), b.CompletionDate)
				assert.Equal(t, time.Second, b.Duration)
				assert.Nil(t, b.Err)
				assert.Equal(t, ScenarioCount{Waiting: 2, Passed: 1}, s.Count)
				assert.Equal(t, ScenarioCount{Waiting: 1, Passed: 1}, s.Features[0].Count)
			},
		},
		{
			name:  "ScenarioFinished without a start moves it out of waiting with its reason",
			given: []Event{runStarted(), RunDraining{At: at(1)}},
			when:  ScenarioFinished{Result: ScenarioResult{Scenario: foreign(planC), Outcome: OutcomeSkipped, Reason: OutcomeReasonDrained}, At: at(2)},
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{cULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				c := s.Features[1].Scenarios[0]
				assert.Equal(t, StateSkipped, c.State)
				assert.Equal(t, OutcomeReasonDrained, c.Reason)
				assert.Equal(t, ScenarioCount{Waiting: 2, Skipped: 1}, s.Count)
				assert.Equal(t, StateSkipped, s.Features[1].State)
				assert.Equal(t, at(2), s.Features[1].CompletionDate)
			},
		},
		{
			name:  "RunDraining dates the drain",
			given: []Event{runStarted()},
			when:  RunDraining{At: at(4)},
			want:  changeShape{Execution: true, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, at(4), s.DrainDate)
				assert.True(t, s.Draining())
				assert.Equal(t, StateRunning, s.State)
			},
		},
		{
			name:  "RunCancelling moves the run to cancelling",
			given: []Event{runStarted()},
			when:  RunCancelling{At: at(4)},
			want:  changeShape{Execution: true, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateCancelling, s.State)
			},
		},
		{
			name:  "RunCancelling twice changes nothing the second time",
			given: []Event{runStarted(), RunCancelling{At: at(4)}},
			when:  RunCancelling{At: at(5)},
			want:  zeroShape,
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateCancelling, s.State)
			},
		},
		{
			name:  "RunFinished ends the run",
			given: allPassed(),
			when:  RunFinished{At: at(9)},
			want:  changeShape{Execution: true, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StatePassed, s.State)
				assert.Equal(t, at(9), s.CompletionDate)
				assert.Nil(t, s.Err)
			},
		},
		{
			name: "a step started after a failed one is ignored",
			given: []Event{runStarted(), started(planA, 1), stepStarted(planA, 0, 1),
				stepFinished(planA, 0, StepStatusFailed, stepErr, 2)},
			when: stepStarted(planA, 1, 2),
			want: zeroShape,
			assert: func(t *testing.T, s *RunState) {
				a := s.Features[0].Scenarios[0]
				assert.Equal(t, State(""), a.Steps[1].State)
			},
		},
		{
			name: "a skipped step keeps no date, duration or span",
			given: []Event{runStarted(), started(planA, 1), stepStarted(planA, 0, 1),
				stepFinished(planA, 0, StepStatusFailed, stepErr, 2), stepStarted(planA, 1, 2)},
			when: stepFinished(planA, 1, StepStatusSkipped, nil, 3),
			want: changeShape{Scenarios: []string{aULID}, Step: 1},
			assert: func(t *testing.T, s *RunState) {
				step := s.Features[0].Scenarios[0].Steps[1]
				assert.Equal(t, StateSkipped, step.State)
				assert.True(t, step.StartDate.IsZero())
				assert.Zero(t, step.Duration)
				assert.Empty(t, step.SpanID)
				assert.Equal(t, 0, s.Features[0].Scenarios[0].FailedStep)
			},
		},
		{
			name: "the scenario's error is the step's: written once",
			given: []Event{runStarted(), started(planA, 1), stepStarted(planA, 0, 1),
				stepFinished(planA, 0, StepStatusFailed, stepErr, 2), stepFinished(planA, 1, StepStatusSkipped, nil, 2)},
			when: finished(planA, OutcomeFailed, errors.New(stepErr.Error()), 3),
			want: changeShape{Counts: true, ScenarioState: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				a := s.Features[0].Scenarios[0]
				assert.Nil(t, a.Err)
				assert.Equal(t, 0, a.FailedStep)
				assert.False(t, a.SetupFailed())
				assert.False(t, a.CleanupFailed())
			},
		},
		{
			name: "cleanup failed after the last step passed",
			given: []Event{runStarted(), started(planB, 1), stepStarted(planB, 0, 1),
				stepFinished(planB, 0, StepStatusPassed, nil, 2)},
			when: finished(planB, OutcomeErrored, cleanupErr, 3),
			want: changeShape{Counts: true, ScenarioState: true, Scenarios: []string{bULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				b := s.Features[0].Scenarios[1]
				assert.Equal(t, cleanupErr, b.Err)
				assert.Equal(t, -1, b.FailedStep)
				assert.True(t, b.CleanupFailed())
				assert.False(t, b.SetupFailed())
			},
		},
		{
			name: "a step and the cleanup failed",
			given: []Event{runStarted(), started(planB, 1), stepStarted(planB, 0, 1),
				stepFinished(planB, 0, StepStatusFailed, stepErr, 2)},
			when: finished(planB, OutcomeFailed, errors.Join(stepErr, cleanupErr), 3),
			want: changeShape{Counts: true, ScenarioState: true, Scenarios: []string{bULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				b := s.Features[0].Scenarios[1]
				assert.Equal(t, 0, b.FailedStep)
				assert.Equal(t, errors.Join(stepErr, cleanupErr).Error(), b.Err.Error())
			},
		},
		{
			name:  "setup failed: no step ran",
			given: []Event{runStarted(), started(planA, 1), stepFinished(planA, 0, StepStatusSkipped, nil, 2), stepFinished(planA, 1, StepStatusSkipped, nil, 2)},
			when:  finished(planA, OutcomeErrored, errors.New("setup: boom"), 3),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				a := s.Features[0].Scenarios[0]
				assert.True(t, a.SetupFailed())
				assert.EqualError(t, a.Err, "setup: boom")
			},
		},
		{
			name:  "a passed scenario keeps no error",
			given: []Event{runStarted(), started(planC, 1)},
			when:  finished(planC, OutcomePassed, errors.New("ignored"), 2),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{cULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Nil(t, s.Features[1].Scenarios[0].Err)
			},
		},
		{
			name:  "feature: one running and one waiting is RUNNING",
			given: []Event{runStarted()},
			when:  started(planA, 1),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateRunning, s.Features[0].State)
				assert.True(t, s.Features[0].CompletionDate.IsZero())
			},
		},
		{
			name:  "feature: one passed and one waiting is RUNNING",
			given: []Event{runStarted(), started(planA, 1)},
			when:  finished(planA, OutcomePassed, nil, 2),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateRunning, s.Features[0].State)
				assert.True(t, s.Features[0].CompletionDate.IsZero())
			},
		},
		{
			name:  "feature: passed and failed is FAILED, completed at its last scenario",
			given: []Event{runStarted(), started(planA, 1), finished(planA, OutcomePassed, nil, 2), started(planB, 2)},
			when:  finished(planB, OutcomeFailed, errors.New("x"), 4),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{bULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateFailed, s.Features[0].State)
				assert.Equal(t, at(4), s.Features[0].CompletionDate)
				assert.Equal(t, at(1), s.Features[0].StartDate)
			},
		},
		{
			name:  "feature: errored and cancelled is ERRORED",
			given: []Event{runStarted(), started(planA, 1), finished(planA, OutcomeErrored, errors.New("x"), 2)},
			when:  finished(planB, OutcomeCancelled, nil, 3),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{bULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateErrored, s.Features[0].State)
			},
		},
		{
			name:  "feature: skipped and passed is SKIPPED",
			given: []Event{runStarted(), started(planB, 1), finished(planB, OutcomePassed, nil, 2)},
			when:  finished(planA, OutcomeSkipped, nil, 3),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateSkipped, s.Features[0].State)
			},
		},
		{
			name:  "feature: none started is WAITING",
			given: []Event{runStarted()},
			when:  started(planC, 1),
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{cULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateWaiting, s.Features[0].State)
				assert.Equal(t, StateRunning, s.Features[1].State)
			},
		},
		{
			name:  "execution: one skipped is FAILED",
			given: append(allPassed()[:len(allPassed())-1], finished(planC, OutcomeSkipped, nil, 8)),
			when:  RunFinished{At: at(9)},
			want:  changeShape{Execution: true, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateFailed, s.State)
			},
		},
		{
			name:  "execution: an error is ERRORED",
			given: allPassed(),
			when:  RunFinished{Err: errors.New("execution: boom"), At: at(9)},
			want:  changeShape{Execution: true, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateErrored, s.State)
				assert.EqualError(t, s.Err, "execution: boom")
			},
		},
		{
			name:  "execution: cancelling then an error is CANCELLED",
			given: []Event{runStarted(), RunCancelling{At: at(1)}},
			when:  RunFinished{Err: errors.New("execution: cancelled"), At: at(2)},
			want:  changeShape{Execution: true, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateCancelled, s.State)
			},
		},
		{
			name:  "execution: a cancel after the end changes nothing",
			given: append(allPassed(), RunFinished{At: at(9)}),
			when:  RunCancelling{At: at(10)},
			want:  zeroShape,
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StatePassed, s.State)
			},
		},
		{
			name:  "an event carrying a foreign pickle id resolves to the plan's id",
			given: []Event{runStarted()},
			when:  ScenarioStarted{Scenario: Scenario{Source: planA.Scenario.Source, Pickle: &messages.Pickle{Id: "7", Location: &messages.Location{Line: 3}}}, At: at(1)},
			want:  changeShape{Counts: true, ScenarioState: true, Scenarios: []string{aULID}, Step: -1},
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, aULID, s.Features[0].Scenarios[0].Scenario.Id)
			},
		},
		{
			name:  "an unknown scenario changes nothing",
			given: []Event{runStarted()},
			when:  started(plannedScenario("X", f1ULID, "/c/other.feature", 3), 1),
			want:  zeroShape,
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, ScenarioCount{Waiting: 3}, s.Count)
			},
		},
		{
			name:  "an unknown step index changes nothing",
			given: []Event{runStarted(), started(planA, 1)},
			when:  stepStarted(planA, 2, 2),
			want:  zeroShape,
		},
		{
			name: "the zero value before RunStarted ignores events",
			when: started(planA, 1),
			want: zeroShape,
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, State(""), s.State)
				assert.Empty(t, s.Features)
			},
		},
		{
			name:  "a second RunStarted changes nothing",
			given: []Event{runStarted(), started(planA, 1)},
			when:  runStarted(),
			want:  zeroShape,
			assert: func(t *testing.T, s *RunState) {
				assert.Equal(t, StateRunning, s.Features[0].Scenarios[0].State)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var s RunState
			for _, e := range tt.given {
				s.Apply(e)
			}

			// Act
			got := s.Apply(tt.when)

			// Assert
			assert.Equal(t, tt.want, shapeOf(got))
			if tt.assert != nil {
				tt.assert(t, &s)
			}
		})
	}
}

// allPassed is a run whose three scenarios passed, RunFinished excepted.
func allPassed() []Event {
	return []Event{
		runStarted(),
		started(planA, 1), stepStarted(planA, 0, 1), stepFinished(planA, 0, StepStatusPassed, nil, 2),
		stepStarted(planA, 1, 2), stepFinished(planA, 1, StepStatusPassed, nil, 3), finished(planA, OutcomePassed, nil, 3),
		started(planB, 3), stepStarted(planB, 0, 3), stepFinished(planB, 0, StepStatusPassed, nil, 4), finished(planB, OutcomePassed, nil, 4),
		started(planC, 5), finished(planC, OutcomePassed, nil, 8),
	}
}

func TestRunStateCounts(t *testing.T) {
	events := append(allPassed(), RunFinished{At: at(9)})
	for n := 1; n <= len(events); n++ {
		// Arrange
		var s RunState

		// Act
		for _, e := range events[:n] {
			s.Apply(e)
		}

		// Assert
		assert.Equal(t, 3, s.Count.Total(), "after %d events", n)
		var sum ScenarioCount
		for _, f := range s.Features {
			sum.Waiting += f.Count.Waiting
			sum.Running += f.Count.Running
			sum.Passed += f.Count.Passed
			sum.Failed += f.Count.Failed
			sum.Errored += f.Count.Errored
			sum.Skipped += f.Count.Skipped
			sum.Cancelled += f.Count.Cancelled
		}
		assert.Equal(t, s.Count, sum, "after %d events", n)
	}
}

func TestRunStateLookups(t *testing.T) {
	// Arrange
	var s RunState

	// Act
	s.Apply(runStarted())

	// Assert
	require.NotNil(t, s.Feature(f2ULID))
	assert.Equal(t, "F2", s.Feature(f2ULID).Name)
	assert.Nil(t, s.Feature("missing"))
	var ids []string
	for sc := range s.Scenarios() {
		ids = append(ids, sc.Scenario.Id)
	}
	assert.Equal(t, []string{aULID, bULID, cULID}, ids)
	assert.False(t, s.Draining())
}

func TestRunStateIsPure(t *testing.T) {
	// Arrange
	events := append(allPassed(), RunFinished{At: at(9)})
	var first, second RunState

	// Act
	for _, e := range events {
		first.Apply(e)
		second.Apply(e)
	}

	// Assert
	assert.Equal(t, first, second)
}
