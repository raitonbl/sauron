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

// maxErrorBytes bounds an error kept in memory: a step's, a scenario's, an execution's.
const maxErrorBytes = 8 << 10

// execution is one scheduled run. Lock order: execution, then level 2's turn (inside publish).
type execution struct {
	mu sync.RWMutex
	// snapshot's Count and EventID are filled by current.
	snapshot service.ExecutionSnapshot
	state    service.RunState
	// started says RunStartedEvent was folded.
	started   bool
	cancelled bool
	cancel    context.CancelFunc
	drain     chan struct{}
	drainOnce sync.Once
	// done is closed after the final state and its change were published.
	done chan struct{}
	err  error
	// publish is called under mu.
	publish func(service.ExecutionChange)
	lastID  func() string
	now     func() time.Time
}

func (e *execution) consume(events <-chan event.Envelope[service.Event]) {
	for env := range events {
		e.apply(env.Event)
	}
}

// apply's every change carries the snapshot taken before its own publish.
func (e *execution) apply(ev service.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	change := e.state.Apply(e.cutErrors(ev))
	_, runStarted := ev.(service.RunStartedEvent)
	if runStarted && !e.started && e.state.State != "" {
		e.started = true
		e.snapshot.StartDate = e.state.StartDate.UTC()
		if e.snapshot.State != service.StateCancelling {
			e.snapshot.State = service.StateRunning
		}
		e.publish(service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: e.current()})
	}
	if change.ScenarioState {
		for _, sc := range change.Scenarios {
			e.publish(service.ExecutionChange{Kind: service.ScenarioStateChanged, Execution: e.current(), Run: &e.state, Scenario: sc})
		}
	}
	if change.Counts && !runStarted {
		e.publish(service.ExecutionChange{Kind: service.ExecutionCountsChanged, Execution: e.current(), Run: &e.state})
	}
	if (change.Step != nil || change.Activity) && len(change.Scenarios) > 0 {
		e.publish(service.ExecutionChange{
			Kind:      service.ScenarioAttributeChanged,
			Execution: e.current(),
			Scenario:  change.Scenarios[0],
			Step:      change.Step,
			Activity:  change.Activity,
		})
	}
}

// cutErrors cuts a step's error and a scenario's; the scenario's error that repeats its step's
// stays the same text, so the fold still sees them as one.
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
		return errors.New(e.cut(err.Error(), maxErrorBytes))
	}
	return err
}

// current is a copy of the snapshot with its counts and level 2's last event id; the caller
// holds the lock.
func (e *execution) current() service.ExecutionSnapshot {
	s := e.snapshot
	s.Parameters = maps.Clone(s.Parameters)
	s.Count = e.state.Count
	s.EventID = e.lastID()
	return s
}

// announce publishes the execution's creation and returns the snapshot taken after it.
func (e *execution) announce() service.ExecutionSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.publish(service.ExecutionChange{Kind: service.ExecutionCreated, Execution: e.current()})
	return e.current()
}

func (e *execution) get() service.ExecutionSnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.current()
}

// requestCancel moves an unfinished execution to CANCELLING and cancels its run; a repeat
// changes nothing.
func (e *execution) requestCancel() (service.ExecutionSnapshot, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snapshot.State.Finished() {
		return e.current(), service.ErrAlreadyFinished
	}
	if e.cancelled {
		return e.current(), nil
	}
	e.cancelled = true
	e.snapshot.State = service.StateCancelling
	e.cancel()
	e.publish(service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: e.current()})
	return e.current(), nil
}

func (e *execution) requestDrain() {
	e.drainOnce.Do(func() { close(e.drain) })
}

// finish sets the final state once the run has returned and its events are folded, then closes
// done; a second call changes nothing.
func (e *execution) finish(err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snapshot.State.Finished() {
		return
	}
	switch {
	case e.cancelled:
		e.snapshot.State = service.StateCancelled
	case !e.started || err != nil:
		e.snapshot.State = service.StateErrored
		if err != nil {
			e.snapshot.Error = e.cut(err.Error(), maxErrorBytes)
		}
	case e.state.State.Finished():
		// The fold says PASSED or FAILED here: its ERRORED comes with a run error, its CANCELLED with a cancel.
		e.snapshot.State = e.state.State
	default:
		// The run returned without telling its end.
		e.snapshot.State = service.StateErrored
	}
	e.snapshot.CompletionDate = e.now().UTC()
	e.err = err
	e.publish(service.ExecutionChange{Kind: service.ExecutionStateChanged, Execution: e.current()})
	close(e.done)
}

// cut shortens s to at most n bytes, on a character boundary.
func (e *execution) cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := n
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}
