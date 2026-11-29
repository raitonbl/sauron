package service

import (
	"context"
	"errors"
	"time"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/event"
)

// RunnerFactory runs one execution's plan to its end under cfg, the execution's own configuration.
type RunnerFactory func(ctx context.Context, cfg config.Configuration, plan ExecutionPlan) (*ExecutionResult, error)

// Observer reads an execution's events until the channel closes.
type Observer func(events <-chan event.Envelope[Event])

type ExecutionSpec struct {
	Name, Path, ReportDirectory string
	Parameters                  map[string]string
	MaximumConcurrency          int
	// Observers are attached to the execution's bus before it starts.
	Observers []Observer
}

type ExecutionSnapshot struct {
	ID, Name, Path, ReportDirectory string
	Parameters                      map[string]string
	MaximumConcurrency              int
	State                           State
	// Error is cut to 8 KiB.
	Error                                   string
	CreationDate, StartDate, CompletionDate time.Time
	Count                                   ScenarioCount
	// EventID is the last API event the snapshot reflects.
	EventID string
}

// ExecutionService holds many executions, each run from its own plan.
type ExecutionService interface {
	Schedule(ctx context.Context, spec ExecutionSpec) (ExecutionSnapshot, error)
	// Conflicts lists what a Schedule of name and reportDirectory would clash with, reserving nothing.
	Conflicts(name, reportDirectory string) ([]error, error)
	Cancel(id string) (ExecutionSnapshot, error)
	Drain(id string) error
	Remove(id string) error
	Get(id string) (ExecutionSnapshot, error)
	List() (all []ExecutionSnapshot, eventID string)
	// View calls read with the execution's snapshot and state, both valid only during the call. read runs under the
	// execution's read lock, so it must not call the ExecutionService.
	View(id string, read func(ExecutionSnapshot, *RunState)) error
	Wait(ctx context.Context, id string) (*ExecutionResult, error)
	Stop(ctx context.Context) error
	Subscribe(from string, accept func(APIEvent) bool) *event.Subscription[APIEvent]
}

var (
	ErrNotFound             = errors.New("service: no such execution")
	ErrNameTaken            = errors.New("service: name used by a live execution")
	ErrReportDirectoryInUse = errors.New("service: report directory used by a live execution")
	ErrNotFinished          = errors.New("service: the execution has not finished")
	ErrAlreadyFinished      = errors.New("service: the execution has finished")
	ErrShuttingDown         = errors.New("service: shutting down")
)

// ConflictError holds every clash of a Schedule, the name's first.
type ConflictError struct{ Conflicts []error }

func (e *ConflictError) Error() string { return errors.Join(e.Conflicts...).Error() }

func (e *ConflictError) Unwrap() []error { return e.Conflicts }
