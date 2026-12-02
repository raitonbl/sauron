package service

import (
	"context"
	"errors"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// Reads an execution's events until the channel closes.
type Observer func(events <-chan event.Envelope[model.Event])

type ExecutionSpec struct {
	Name string
	// Where the project comes from, as shown and reported: a folder, a feature file or a Git URI (Project.Location()).
	Path string
	// Names are unique among the project's kept executions, and its executions are scheduled under its lock.
	// "" for a feature file run on its own.
	Project string
	// Recorded with the parameter values; "" for a local project.
	Commit string
	// As given to ParseSelection; none runs every scenario.
	Scenarios []string
	// Called under the project's lock once the execution's folder dir exists ("" without a store), for the tree the
	// run reads. The execution closes the source when its run ends. Its error refuses the Schedule.
	Open func(ctx context.Context, dir string) (*ProjectSource, error)
	// "" has Schedule make a new temporary folder, which Remove deletes with the execution.
	ReportDirectory string
	// As RunPlan's. shortcut: removed once Open replaces it.
	WorkDirectory      string
	Parameters         map[string]string
	MaximumConcurrency int
	Tags               []string
	Description        string
	// Attached to the execution's bus before it starts.
	Observers []Observer
}

type ExecutionService interface {
	Schedule(ctx context.Context, spec ExecutionSpec) (model.ExecutionSnapshot, error)
	// Lists what a Schedule of name in project would clash with, reserving nothing.
	Conflicts(project, name string) ([]error, error)
	Cancel(id string) (model.ExecutionSnapshot, error)
	Drain(id string) error
	// Deletes the report folder Schedule made before it forgets the execution.
	Remove(id string) error
	Get(id string) (model.ExecutionSnapshot, error)
	List() (all []model.ExecutionSnapshot, eventID string)
	// Calls read with the execution's snapshot and state, both valid only during the call. read runs under the
	// execution's read lock, so it must not call the ExecutionService.
	View(id string, read func(model.ExecutionSnapshot, *model.RunState)) error
	// Returns the final snapshot and the run's error once the execution has finished.
	Wait(ctx context.Context, id string) (model.ExecutionSnapshot, error)
	Stop(ctx context.Context) error
	Subscribe(from string, accept func(model.APIEvent) bool) *event.Subscription[model.APIEvent]
	// Under project's lock, once none of its executions is unfinished (ErrProjectRunning otherwise, nothing removed):
	// removes every kept execution of project, each publishing its ExecutionDeleted, then the project's folder of
	// executions, then runs then. No Schedule of project registers until then returns. then must never call back
	// into the ExecutionService (same lock). ErrShuttingDown once Stop began.
	RemoveProject(project string, then func() error) error
}

var (
	ErrExecutionNotFound        = errors.New("service: no such execution")
	ErrNameTaken                = errors.New("service: name used by a live execution")
	ErrExecutionNotFinished     = errors.New("service: the execution has not finished")
	ErrExecutionAlreadyFinished = errors.New("service: the execution has finished")
	ErrShuttingDown             = errors.New("service: shutting down")
)
