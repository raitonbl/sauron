package scheduler

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// Bounds an error kept in memory: a step's, a scenario's, a run's, an execution's.
const maxErrorBytes = 8 << 10

// Lock order: execution, then the API event bus's turn (inside publish).
type execution struct {
	mu sync.RWMutex
	// Count and EventID are filled by snapshotLocked.
	snapshot        model.ExecutionSnapshot
	runState        model.RunState
	runStarted      bool
	cancelRequested bool
	cancel          context.CancelFunc
	drain           chan struct{}
	drainOnce       sync.Once
	// Closed after the final state and its change were published.
	done chan struct{}
	err  error
	// Called under mu.
	publish        func(model.ExecutionChange)
	lastAPIEventID func() string
	now            func() time.Time
}

func (e *execution) consume(events <-chan event.Envelope[model.Event]) {
	for env := range events {
		e.apply(env.Event)
	}
}

// Every change carries the snapshot taken before its own publish.
func (e *execution) apply(ev model.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	change := e.runState.Apply(model.MapErrors(ev, e.cutError))
	_, runStarted := ev.(model.RunStartedEvent)
	if runStarted && !e.runStarted && e.runState.State != "" {
		e.runStarted = true
		e.snapshot.StartDate = e.runState.StartDate.UTC()
		if e.snapshot.State != model.ExecutionStateCancelling {
			e.snapshot.State = model.ExecutionStateRunning
		}
		e.publish(model.ExecutionChange{Kind: model.ExecutionStateChanged, Execution: e.snapshotLocked()})
	}
	if change.ScenarioStatesChanged {
		for _, sc := range change.Scenarios {
			e.publish(model.ExecutionChange{Kind: model.ScenarioStateChanged, Execution: e.snapshotLocked(), Run: &e.runState, Scenario: sc})
		}
	}
	if change.CountsChanged && !runStarted {
		e.publish(model.ExecutionChange{Kind: model.ExecutionCountsChanged, Execution: e.snapshotLocked(), Run: &e.runState})
	}
	if (change.Step != nil || change.ActivityChanged) && len(change.Scenarios) > 0 {
		e.publish(model.ExecutionChange{
			Kind:            model.ScenarioAttributeChanged,
			Execution:       e.snapshotLocked(),
			Scenario:        change.Scenarios[0],
			Step:            change.Step,
			ActivityChanged: change.ActivityChanged,
		})
	}
}

// A scenario's error that repeats its step's is cut to the same text, so the run state still sees them as one.
func (e *execution) cutError(err error) error {
	if err != nil && len(err.Error()) > maxErrorBytes {
		return errors.New(e.truncateOnRune(err.Error(), maxErrorBytes))
	}
	return err
}

// The snapshot is the caller's own copy.
func (e *execution) snapshotLocked() model.ExecutionSnapshot {
	s := e.snapshot
	s.Parameters = maps.Clone(s.Parameters)
	s.PresetParameters = maps.Clone(s.PresetParameters)
	s.Scenarios = slices.Clone(s.Scenarios)
	s.Tags = slices.Clone(s.Tags)
	s.Count = e.runState.Count
	s.EventID = e.lastAPIEventID()
	return s
}

// The snapshot returned is taken after the publish.
func (e *execution) announceCreated() model.ExecutionSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.publish(model.ExecutionChange{Kind: model.ExecutionCreated, Execution: e.snapshotLocked()})
	return e.snapshotLocked()
}

func (e *execution) readSnapshot() model.ExecutionSnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.snapshotLocked()
}

// Moves an unfinished execution to CANCELLING and cancels its run; a repeat changes nothing.
func (e *execution) requestCancel() (model.ExecutionSnapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snapshot.State.Finished() {
		return e.snapshotLocked(), service.ErrExecutionAlreadyFinished
	}
	if e.cancelRequested {
		return e.snapshotLocked(), nil
	}
	e.cancelRequested = true
	e.snapshot.State = model.ExecutionStateCancelling
	e.cancel()
	e.publish(model.ExecutionChange{Kind: model.ExecutionStateChanged, Execution: e.snapshotLocked()})
	return e.snapshotLocked(), nil
}

func (e *execution) requestDrain() {
	e.drainOnce.Do(func() { close(e.drain) })
}

// Called once the run has returned and its events are applied; closes done. A second call changes nothing.
func (e *execution) finish(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snapshot.State.Finished() {
		return
	}
	switch {
	case e.cancelRequested:
		e.snapshot.State = model.ExecutionStateStopped
	case !e.runStarted || err != nil:
		e.snapshot.State = model.ExecutionStateErrored
		if err != nil {
			e.snapshot.Error = e.truncateOnRune(err.Error(), maxErrorBytes)
		}
	case e.runState.State.Finished():
		// The run state says COMPLETE or FAILED here: its ERRORED comes with a run error, its STOPPED with a cancel.
		e.snapshot.State = e.runState.State
	default:
		// The run returned without telling its end.
		e.snapshot.State = model.ExecutionStateErrored
	}
	if e.snapshot.State == model.ExecutionStateErrored {
		e.snapshot.ErrorCode = e.errorCodeOf(err)
	}
	e.snapshot.CompletionDate = e.now().UTC()
	e.err = err
	e.publish(model.ExecutionChange{Kind: model.ExecutionStateChanged, Execution: e.snapshotLocked()})
	close(e.done)
}

func (e *execution) errorCodeOf(err error) model.ExecutionErrorCode {
	if errors.Is(err, errNotStarted) {
		return model.ExecutionErrorCodeNotStarted
	}
	if _, ok := errors.AsType[*service.PlanLoadError](err); ok {
		return model.ExecutionErrorCodeProject
	}
	return model.ExecutionErrorCodeInternal
}

func (e *execution) truncateOnRune(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}
