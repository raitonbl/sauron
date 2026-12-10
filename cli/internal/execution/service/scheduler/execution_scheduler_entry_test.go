package scheduler

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

func consumeAll(e *execution, events ...model.Event) {
	ch := make(chan event.Envelope[model.Event], len(events))
	for _, ev := range events {
		ch <- event.Envelope[model.Event]{Event: ev}
	}
	close(ch)
	e.consume(ch)
}

func TestExecutionConsume(t *testing.T) {
	started, sc := runEvents()
	a := sc[0]
	upToA := []model.Event{started, scenarioStarted(a, 1)}
	stepStarted := model.StepStartedEvent{Scenario: a, Index: 0, SpanID: "span", At: atSecond(2)}
	stepPassed := model.StepFinishedEvent{Scenario: a, Index: 0, Status: model.StepStatusPassed, At: atSecond(3)}
	activity := model.ScenarioEngineActivityChangedEvent{Scenario: a, Activity: model.EngineActivity{Branch: "sauron/b"}, At: atSecond(3)}
	tests := []struct {
		name   string
		before []model.Event
		given  model.Event
		want   []model.ExecutionChangeKind
	}{
		{name: "RunStartedEvent", given: started,
			want: []model.ExecutionChangeKind{model.ExecutionStateChanged, model.ScenarioStateChanged, model.ScenarioStateChanged}},
		{name: "ScenarioStartedEvent", before: []model.Event{started}, given: scenarioStarted(a, 1),
			want: []model.ExecutionChangeKind{model.ScenarioStateChanged, model.ExecutionCountsChanged}},
		{name: "StepStartedEvent", before: upToA, given: stepStarted,
			want: []model.ExecutionChangeKind{model.ScenarioAttributeChanged}},
		{name: "StepFinishedEvent", before: append(slices.Clone(upToA), stepStarted), given: stepPassed,
			want: []model.ExecutionChangeKind{model.ScenarioAttributeChanged}},
		{name: "ScenarioEngineActivityChangedEvent", before: append(slices.Clone(upToA), stepStarted), given: activity,
			want: []model.ExecutionChangeKind{model.ScenarioAttributeChanged}},
		{name: "ScenarioFinishedEvent", before: upToA, given: scenarioFinished(a, model.OutcomePassed, nil, 4),
			want: []model.ExecutionChangeKind{model.ScenarioStateChanged, model.ExecutionCountsChanged}},
		{name: "RunCancellingEvent", before: upToA, given: model.RunCancellingEvent{At: atSecond(5)}},
		{name: "RunFinishedEvent", before: upToA, given: model.RunFinishedEvent{At: atSecond(5)}},
		{name: "an event before the run started", given: scenarioStarted(a, 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, changes := newTestExecution(t)
			consumeAll(e, tt.before...)
			*changes = nil

			// Act
			consumeAll(e, tt.given)

			// Assert
			assert.Equal(t, tt.want, kinds(*changes))
		})
	}
}

func TestExecutionConsumeChangeContent(t *testing.T) {
	// Arrange
	started, sc := runEvents()
	a := sc[0]
	e, changes := newTestExecution(t)

	// Act
	consumeAll(e, started)
	afterStart := slices.Clone(*changes)
	consumeAll(e, scenarioStarted(a, 1))
	*changes = nil
	consumeAll(e, model.StepStartedEvent{Scenario: a, Index: 0, At: atSecond(2)})

	// Assert
	require.Len(t, afterStart, 3)
	first := afterStart[0].Execution
	assert.Equal(t, model.ExecutionStateRunning, first.State)
	assert.Equal(t, testNow, first.StartDate)
	assert.Equal(t, 2, first.Count.Pending)
	assert.Equal(t, "id-0", first.EventID, "the id before its own publish")
	assert.Equal(t, "id-1", afterStart[1].Execution.EventID)
	require.NotNil(t, afterStart[1].Scenario)
	assert.Equal(t, a.Id, afterStart[1].Scenario.Pickle.Id)
	assert.Same(t, &e.runState, afterStart[1].Run)
	assert.Equal(t, sc[1].Id, afterStart[2].Scenario.Pickle.Id)

	require.Len(t, *changes, 1)
	step := (*changes)[0]
	require.NotNil(t, step.Step)
	assert.Equal(t, 0, step.Step.Index)
	assert.False(t, step.ActivityChanged)
	assert.Equal(t, a.Id, step.Scenario.Pickle.Id)
	assert.Equal(t, 1, step.Execution.Count.Running)
}

func TestExecutionConsumeActivityChange(t *testing.T) {
	// Arrange
	started, sc := runEvents()
	e, changes := newTestExecution(t)
	consumeAll(e, started, scenarioStarted(sc[0], 1))
	*changes = nil

	// Act
	consumeAll(e, model.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: model.EngineActivity{Branch: "sauron/b"}, At: atSecond(2)})

	// Assert
	require.Len(t, *changes, 1)
	got := (*changes)[0]
	assert.True(t, got.ActivityChanged)
	assert.Nil(t, got.Step)
	assert.Equal(t, "sauron/b", got.Scenario.Activity.Branch)
}

func TestExecutionRunStartedAfterACancelStaysCancelling(t *testing.T) {
	// Arrange
	started, _ := runEvents()
	e, _ := newTestExecution(t)
	_, err := e.requestCancel()
	require.NoError(t, err)

	// Act
	consumeAll(e, started)

	// Assert
	got := e.readSnapshot()
	assert.Equal(t, model.ExecutionStateCancelling, got.State)
	assert.False(t, got.StartDate.IsZero())
}

func TestExecutionConsumeCutsErrors(t *testing.T) {
	// Arrange
	started, sc := runEvents()
	a := sc[0]
	long := strings.Repeat("a", maxErrorBytes-1) + strings.Repeat("é", 6000)
	e, _ := newTestExecution(t)

	// Act
	consumeAll(e,
		started,
		scenarioStarted(a, 1),
		model.StepStartedEvent{Scenario: a, Index: 0, At: atSecond(2)},
		model.StepFinishedEvent{Scenario: a, Index: 0, Status: model.StepStatusFailed, Err: errors.New(long), At: atSecond(3)},
		scenarioFinished(a, model.OutcomeFailed, errors.New(long), 4),
		model.RunFinishedEvent{Err: errors.New(long), At: atSecond(5)},
	)

	// Assert
	state := e.runState.Scenario(a.Id)
	require.NotNil(t, state)
	require.Error(t, state.Steps[0].Err)
	stepErr := state.Steps[0].Err.Error()
	assert.Len(t, stepErr, maxErrorBytes-1, "the cut backs off the two-byte rune")
	assert.True(t, utf8.ValidString(stepErr))
	assert.NoError(t, state.Err, "the scenario's error repeats the step's and is not kept twice")
	require.Error(t, e.runState.Err)
	assert.Len(t, e.runState.Err.Error(), maxErrorBytes-1, "the run's error is cut like the others")
}

func TestExecutionCurrentSnapshotClonesItsCollections(t *testing.T) {
	// Arrange
	e, _ := newTestExecution(t)
	e.snapshot.Scenarios = []string{"a.feature"}
	e.snapshot.Tags = []string{"nightly"}

	// Act
	got := e.readSnapshot()
	got.Parameters["version"] = "2"
	got.Scenarios[0] = "b.feature"
	got.Tags[0] = "weekly"

	// Assert
	assert.Equal(t, map[string]string{"version": "1"}, e.readSnapshot().Parameters)
	assert.Equal(t, []string{"a.feature"}, e.readSnapshot().Scenarios)
	assert.Equal(t, []string{"nightly"}, e.readSnapshot().Tags)
	assert.Equal(t, "id-0", got.EventID)
}

func TestExecutionFinish(t *testing.T) {
	started, sc := runEvents()
	finishBoth := func(a, b model.Outcome) []model.Event {
		return []model.Event{
			started,
			scenarioStarted(sc[0], 1), scenarioFinished(sc[0], a, nil, 2),
			scenarioStarted(sc[1], 3), scenarioFinished(sc[1], b, nil, 4),
		}
	}
	runFinished := model.RunFinishedEvent{At: atSecond(5)}
	type finishCase struct {
		name     string
		events   []model.Event
		cancel   bool
		err      error
		want     model.ExecutionState
		wantErr  string
		wantCode model.ExecutionErrorCode
	}
	arrange := func(e *execution, tt finishCase) {
		consumeAll(e, tt.events...)
		if tt.cancel {
			_, _ = e.requestCancel()
		}
	}
	tests := []finishCase{
		{name: "fails before it started", err: errBoom, want: model.ExecutionStateErrored, wantErr: "boom", wantCode: model.ExecutionErrorCodeInternal},
		{name: "refused without an error before it started", want: model.ExecutionStateErrored, wantCode: model.ExecutionErrorCodeInternal},
		{name: "a run that could not be started", err: fmt.Errorf("%w: %w", errNotStarted, errBoom), want: model.ExecutionStateErrored,
			wantErr: "scheduler: start: boom", wantCode: model.ExecutionErrorCodeNotStarted},
		{name: "a plan that could not be loaded from the project", err: errors.Join(&service.PlanLoadError{Err: errBoom}, nil), want: model.ExecutionStateErrored,
			wantErr: "boom", wantCode: model.ExecutionErrorCodeProject},
		{name: "cancelled before it started", cancel: true, err: context.Canceled, want: model.ExecutionStateStopped},
		{name: "cancelled while failing", events: []model.Event{started, scenarioStarted(sc[0], 1), scenarioFinished(sc[0], model.OutcomeFailed, nil, 2)},
			cancel: true, want: model.ExecutionStateStopped},
		{name: "the fold's failed", events: append(finishBoth(model.OutcomeFailed, model.OutcomePassed), runFinished), want: model.ExecutionStateFailed},
		{name: "the fold's passed", events: append(finishBoth(model.OutcomePassed, model.OutcomePassed), runFinished), want: model.ExecutionStateComplete},
		{name: "a report error after a passing fold ends errored", events: append(finishBoth(model.OutcomePassed, model.OutcomePassed), runFinished),
			err: errBoom, want: model.ExecutionStateErrored, wantErr: "boom", wantCode: model.ExecutionErrorCodeInternal},
		{name: "a run that never told its end ends errored", events: finishBoth(model.OutcomePassed, model.OutcomePassed), want: model.ExecutionStateErrored,
			wantCode: model.ExecutionErrorCodeInternal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, changes := newTestExecution(t)
			arrange(e, tt)

			// Act
			e.finish(tt.err)
			recorded := len(*changes)
			e.finish(nil)

			// Assert
			got := e.readSnapshot()
			assert.Equal(t, tt.want, got.State)
			assert.Equal(t, tt.wantErr, got.Error)
			assert.Equal(t, tt.wantCode, got.ErrorCode)
			assert.Equal(t, testNow, got.CompletionDate)
			assert.True(t, closed(e.done))
			assert.Equal(t, tt.err, e.err)
			require.Len(t, *changes, recorded, "a second finish records nothing")
			last := (*changes)[recorded-1]
			assert.Equal(t, model.ExecutionStateChanged, last.Kind)
			assert.Equal(t, tt.want, last.Execution.State)
			assert.Equal(t, testNow, last.Execution.CompletionDate)
		})
	}
}

func TestExecutionFinishCutsALongError(t *testing.T) {
	// Arrange
	e, _ := newTestExecution(t)

	// Act
	e.finish(errors.New(strings.Repeat("x", maxErrorBytes+100)))

	// Assert
	assert.Len(t, e.readSnapshot().Error, maxErrorBytes)
}

func TestExecutionRequestCancel(t *testing.T) {
	// Arrange
	started, _ := runEvents()
	e, changes := newTestExecution(t)
	ctx, cancel := context.WithCancel(t.Context())
	e.cancel = cancel
	consumeAll(e, started)
	*changes = nil

	// Act
	first, firstErr := e.requestCancel()
	second, secondErr := e.requestCancel()
	recorded := slices.Clone(*changes)
	e.finish(nil)
	last, lastErr := e.requestCancel()

	// Assert
	require.NoError(t, firstErr)
	assert.Equal(t, model.ExecutionStateCancelling, first.State)
	assert.Equal(t, "id-1", first.EventID, "taken after its own change")
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.NoError(t, secondErr)
	assert.Equal(t, first, second)
	require.Len(t, recorded, 1)
	assert.Equal(t, model.ExecutionStateChanged, recorded[0].Kind)
	assert.Equal(t, model.ExecutionStateCancelling, recorded[0].Execution.State)
	require.ErrorIs(t, lastErr, service.ErrExecutionAlreadyFinished)
	assert.Equal(t, model.ExecutionStateStopped, last.State)
	assert.Len(t, *changes, 2)
}

func TestExecutionRequestDrain(t *testing.T) {
	// Arrange
	e, changes := newTestExecution(t)

	// Act
	e.requestDrain()
	e.requestDrain()

	// Assert
	assert.True(t, closed(e.drain))
	assert.Empty(t, *changes)
}

func TestExecutionTruncateOnRune(t *testing.T) {
	tests := []struct {
		name  string
		given string
		n     int
		want  string
	}{
		{name: "shorter", given: "abc", n: 5, want: "abc"},
		{name: "exact", given: "abc", n: 3, want: "abc"},
		{name: "longer", given: "abcdef", n: 3, want: "abc"},
		{name: "inside a rune", given: "aé", n: 2, want: "a"},
		{name: "after a rune", given: "éa", n: 2, want: "é"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := (&execution{}).truncateOnRune(tt.given, tt.n)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
