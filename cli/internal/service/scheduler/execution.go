package scheduler

import (
	"context"
	"errors"
	"maps"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// Bounds an error kept in memory: a step's, a scenario's, an execution's.
const maxErrorBytes = 8 << 10

// Lock order: execution, then the API event bus's turn (inside publish).
type execution struct {
	mu sync.RWMutex
	// Count and EventID are filled by currentSnapshot.
	snapshot service.ExecutionSnapshot
	// The report folder Schedule made, which Remove deletes; "" for one the caller gave.
	madeReportDirectory string
	runState            service.RunState
	runStarted          bool
	cancelRequested     bool
	cancel              context.CancelFunc
	drain               chan struct{}
	drainOnce           sync.Once
	// Closed after the final state and its change were published.
	done chan struct{}
	err  error
	// Called under mu.
	publish        func(service.ExecutionChange)
	lastAPIEventID func() string
	now            func() time.Time
}

func (e *execution) consume(events <-chan event.Envelope[service.Event]) {
	for env := range events {
		e.apply(env.Event)
	}
}

// Every change carries the snapshot taken before its own publish.
func (e *execution) apply(ev service.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	change := e.runState.Apply(e.cutErrors(ev))
	_, runStarted := ev.(service.RunStartedEvent)
	if runStarted && !e.runStarted && e.runState.State != "" {
		e.runStarted = true
		e.snapshot.StartDate = e.runState.StartDate.UTC()
		if e.snapshot.State != service.ExecutionStateCancelling {
			e.snapshot.State = service.ExecutionStateRunning
		}
		e.publish(service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: e.currentSnapshot()})
	}
	if change.ScenarioStatesChanged {
		for _, sc := range change.Scenarios {
			e.publish(service.ExecutionChange{Kind: service.ScenarioStateChanged, Execution: e.currentSnapshot(), Run: &e.runState, Scenario: sc})
		}
	}
	if change.CountsChanged && !runStarted {
		e.publish(service.ExecutionChange{Kind: service.ExecutionCountsChanged, Execution: e.currentSnapshot(), Run: &e.runState})
	}
	if (change.Step != nil || change.ActivityChanged) && len(change.Scenarios) > 0 {
		e.publish(service.ExecutionChange{
			Kind:            service.ScenarioAttributeChanged,
			Execution:       e.currentSnapshot(),
			Scenario:        change.Scenarios[0],
			Step:            change.Step,
			ActivityChanged: change.ActivityChanged,
		})
	}
}

// A scenario's error that repeats its step's is cut to the same text, so the run state still sees them as one.
func (ex *execution) cutErrors(ev service.Event) service.Event {
	switch e := ev.(type) {
	case service.StepFinishedEvent:
		e.Err = ex.cutError(e.Err)
		return e
	case service.ScenarioFinishedEvent:
		e.Result.Err = ex.cutError(e.Result.Err)
		return e
	}
	return ev
}

func (e *execution) cutError(err error) error {
	if err != nil && len(err.Error()) > maxErrorBytes {
		return errors.New(e.truncateOnRune(err.Error(), maxErrorBytes))
	}
	return err
}

// The caller holds the lock.
func (e *execution) currentSnapshot() service.ExecutionSnapshot {
	s := e.snapshot
	s.Parameters = maps.Clone(s.Parameters)
	s.Count = e.runState.Count
	s.EventID = e.lastAPIEventID()
	return s
}

// The snapshot returned is taken after the publish.
func (e *execution) announceCreated() service.ExecutionSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.publish(service.ExecutionChange{Kind: service.ExecutionCreated, Execution: e.currentSnapshot()})
	return e.currentSnapshot()
}

func (e *execution) readSnapshot() service.ExecutionSnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.currentSnapshot()
}

// Moves an unfinished execution to CANCELLING and cancels its run; a repeat changes nothing.
func (e *execution) requestCancel() (service.ExecutionSnapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snapshot.State.Finished() {
		return e.currentSnapshot(), service.ErrExecutionAlreadyFinished
	}
	if e.cancelRequested {
		return e.currentSnapshot(), nil
	}
	e.cancelRequested = true
	e.snapshot.State = service.ExecutionStateCancelling
	e.cancel()
	e.publish(service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: e.currentSnapshot()})
	return e.currentSnapshot(), nil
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
		e.snapshot.State = service.ExecutionStateStopped
	case !e.runStarted || err != nil:
		e.snapshot.State = service.ExecutionStateErrored
		if err != nil {
			e.snapshot.Error = e.truncateOnRune(err.Error(), maxErrorBytes)
		}
	case e.runState.State.Finished():
		// The run state says COMPLETE or FAILED here: its ERRORED comes with a run error, its STOPPED with a cancel.
		e.snapshot.State = e.runState.State
	default:
		// The run returned without telling its end.
		e.snapshot.State = service.ExecutionStateErrored
	}
	e.snapshot.CompletionDate = e.now().UTC()
	e.err = err
	e.publish(service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: e.currentSnapshot()})
	close(e.done)
}

func (e *execution) truncateOnRune(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := n
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}
