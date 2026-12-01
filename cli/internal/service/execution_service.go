package service

import (
	"context"
	"errors"
	"time"

	"github.com/raitonbl/sauron/cli/pkg/event"
)

// Reads an execution's events until the channel closes.
type Observer func(events <-chan event.Envelope[Event])

type ExecutionSpec struct {
	Name, Path string
	// "" has Schedule make a new temporary folder, which Remove deletes with the execution.
	ReportDirectory string
	// As RunPlan's.
	WorkDirectory      string
	Parameters         map[string]string
	MaximumConcurrency int
	Tags               []string
	Description        string
	// Attached to the execution's bus before it starts.
	Observers []Observer
}

type ExecutionSnapshot struct {
	ID, Name, Path, ReportDirectory string
	Parameters                      map[string]string
	MaximumConcurrency              int
	Tags                            []string
	Description                     string
	State                           ExecutionState
	// Cut to 8 KiB.
	Error                                   string
	CreationDate, StartDate, CompletionDate time.Time
	Count                                   ScenarioCount
	// The last API event the snapshot reflects.
	EventID string
}

type ExecutionService interface {
	Schedule(ctx context.Context, spec ExecutionSpec) (ExecutionSnapshot, error)
	// Lists what a Schedule of name would clash with, reserving nothing.
	Conflicts(name string) ([]error, error)
	Cancel(id string) (ExecutionSnapshot, error)
	Drain(id string) error
	// Deletes the report folder Schedule made before it forgets the execution.
	Remove(id string) error
	Get(id string) (ExecutionSnapshot, error)
	List() (all []ExecutionSnapshot, eventID string)
	// Calls read with the execution's snapshot and state, both valid only during the call. read runs under the
	// execution's read lock, so it must not call the ExecutionService.
	View(id string, read func(ExecutionSnapshot, *RunState)) error
	// Returns the final snapshot and the run's error once the execution has finished.
	Wait(ctx context.Context, id string) (ExecutionSnapshot, error)
	Stop(ctx context.Context) error
	Subscribe(from string, accept func(APIEvent) bool) *event.Subscription[APIEvent]
}

var (
	ErrExecutionNotFound        = errors.New("service: no such execution")
	ErrNameTaken                = errors.New("service: name used by a live execution")
	ErrExecutionNotFinished     = errors.New("service: the execution has not finished")
	ErrExecutionAlreadyFinished = errors.New("service: the execution has finished")
	ErrShuttingDown             = errors.New("service: shutting down")
)

// Every clash of a Schedule, the name's first.
type ConflictError struct{ Conflicts []error }

func (e *ConflictError) Error() string { return errors.Join(e.Conflicts...).Error() }

func (e *ConflictError) Unwrap() []error { return e.Conflicts }
