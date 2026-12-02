// Package scheduler holds many executions in memory and runs each through the Runner it is given.
package scheduler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/oklog/ulid/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

// shortcut: the contract's stubs fail with it until the per-project guard is implemented.
var errNotImplemented = errors.New("scheduler: not implemented")

const (
	replaySize       = 4096
	subscriberBuffer = 256
)

// Lock order: scheduler, execution, the API event bus's turn.
type scheduler struct {
	mu                  sync.RWMutex
	executions          map[string]*execution
	stopping            bool
	runner              service.Runner
	encode              service.APIEventEncoder
	apiEvents           *event.Bus[model.APIEvent]
	now                 func() time.Time
	submitToAppPondPool func(task func()) error
	reportPattern       string
}

type schedulerParams struct {
	fx.In
	Runner service.Runner
	Encode service.APIEventEncoder
	Cfg    config.Configuration
	// Runs each execution's run; it never queues, so the scheduler has no bound of its own.
	AppPondPool pond.Pool `name:"appPondPool"`
}

func newScheduler(in schedulerParams) *scheduler {
	s := &scheduler{
		executions:          map[string]*execution{},
		runner:              in.Runner,
		encode:              in.Encode,
		apiEvents:           event.New[model.APIEvent](event.WithReplay(replaySize)),
		now:                 time.Now,
		submitToAppPondPool: in.AppPondPool.Go,
		reportPattern:       in.Cfg.ReportDirectoryPattern(),
	}
	return s
}

func (s *scheduler) publish(c model.ExecutionChange) {
	s.apiEvents.Publish(s.encode(c))
}

// The run outlives ctx: only Cancel and Stop end it.
func (s *scheduler) Schedule(ctx context.Context, spec service.ExecutionSpec) (model.ExecutionSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return model.ExecutionSnapshot{}, service.ErrShuttingDown
	}
	if conflicts := s.conflicts(spec.Name, spec.ReportDirectory); len(conflicts) > 0 {
		return model.ExecutionSnapshot{}, &model.ConflictError{Conflicts: conflicts}
	}
	var made string
	if spec.ReportDirectory == "" {
		dir, err := os.MkdirTemp("", s.reportPattern)
		if err != nil {
			return model.ExecutionSnapshot{}, fmt.Errorf("scheduler: report directory: %w", err)
		}
		made, spec.ReportDirectory = dir, dir
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	e := &execution{
		snapshot: model.ExecutionSnapshot{
			ID:                 ulid.Make().String(),
			Name:               spec.Name,
			Path:               spec.Path,
			Project:            spec.Project,
			Commit:             spec.Commit,
			Scenarios:          slices.Clone(spec.Scenarios),
			ReportDirectory:    spec.ReportDirectory,
			Parameters:         maps.Clone(spec.Parameters),
			MaximumConcurrency: spec.MaximumConcurrency,
			Tags:               slices.Clone(spec.Tags),
			Description:        spec.Description,
			State:              model.ExecutionStateStarting,
			CreationDate:       s.now().UTC(),
		},
		madeReportDirectory: made,
		cancel:              cancel,
		drain:               make(chan struct{}),
		done:                make(chan struct{}),
		publish:             s.publish,
		lastAPIEventID:      s.apiEvents.LastID,
		now:                 s.now,
	}
	s.executions[e.snapshot.ID] = e
	created := e.announceCreated()
	// The run reads spec after Schedule returned.
	spec.Parameters = maps.Clone(spec.Parameters)
	// Refused only while the graph stops: the execution is announced, so it ends errored.
	if err := s.submitToAppPondPool(func() { s.run(runCtx, e, spec) }); err != nil {
		cancel()
		e.finish(fmt.Errorf("scheduler: start: %w", err))
	}
	return created, nil
}

func (s *scheduler) run(ctx context.Context, e *execution, spec service.ExecutionSpec) {
	bus := event.New[model.Event]()
	var err error
	for _, consume := range append([]service.Observer{e.consume}, spec.Observers...) {
		if _, err = bus.Attach(s.submitToAppPondPool, consume); err != nil {
			err = fmt.Errorf("scheduler: start: %w", err)
			break
		}
	}
	if err == nil {
		err = s.runner.Run(ctx, service.RunPlan{
			ID:                 e.snapshot.ID,
			Name:               spec.Name,
			Path:               spec.Path,
			WorkDirectory:      spec.WorkDirectory,
			ReportDirectory:    spec.ReportDirectory,
			Events:             bus,
			Drain:              e.drain,
			Parameters:         spec.Parameters,
			MaximumConcurrency: spec.MaximumConcurrency,
		})
	}
	// A run refused before it published anything, or never started, never closed the bus.
	bus.Close()
	bus.Wait()
	e.cancel()
	e.finish(err)
}

// shortcut: names are unique among every execution in memory, whatever its project, until names are kept per project.
func (s *scheduler) Conflicts(_, name string) ([]error, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping {
		return nil, service.ErrShuttingDown
	}
	return s.conflicts(name, ""), nil
}

// Lists the name's clash first; the caller holds the lock. A name clashes with every execution in memory; a
// report directory the caller gave must be empty or missing.
func (s *scheduler) conflicts(name, reportDirectory string) []error {
	var out []error
	for _, e := range s.executions {
		if name != "" && e.readSnapshot().Name == name {
			out = append(out, service.ErrNameTaken)
			break
		}
	}
	if reportDirectory != "" {
		if err := fs.CheckEmptyDir(reportDirectory); err != nil {
			out = append(out, fmt.Errorf("report directory %s: %w", reportDirectory, err))
		}
	}
	return out
}

func (s *scheduler) find(id string) (*execution, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.executions[id]
	if !ok {
		return nil, service.ErrExecutionNotFound
	}
	return e, nil
}

func (s *scheduler) Cancel(id string) (model.ExecutionSnapshot, error) {
	e, err := s.find(id)
	if err != nil {
		return model.ExecutionSnapshot{}, err
	}
	return e.requestCancel()
}

func (s *scheduler) Drain(id string) error {
	e, err := s.find(id)
	if err != nil {
		return err
	}
	e.requestDrain()
	return nil
}

// Deletes the report folder Schedule made first, so a failed delete leaves the execution listed and the delete can be
// retried; a folder the caller gave stays on disk.
func (s *scheduler) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.executions[id]
	if !ok {
		return service.ErrExecutionNotFound
	}
	last := e.readSnapshot()
	if !last.State.Finished() {
		return service.ErrExecutionNotFinished
	}
	if e.madeReportDirectory != "" {
		if err := os.RemoveAll(e.madeReportDirectory); err != nil {
			return fmt.Errorf("scheduler: remove report directory: %w", err)
		}
	}
	delete(s.executions, id)
	s.publish(model.ExecutionChange{Kind: model.ExecutionDeleted, Execution: last})
	return nil
}

func (s *scheduler) Get(id string) (model.ExecutionSnapshot, error) {
	e, err := s.find(id)
	if err != nil {
		return model.ExecutionSnapshot{}, err
	}
	return e.readSnapshot(), nil
}

// Reads the event id before the snapshots, so it is never newer than what they reflect.
func (s *scheduler) List() ([]model.ExecutionSnapshot, string) {
	eventID := s.apiEvents.LastID()
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := make([]model.ExecutionSnapshot, 0, len(s.executions))
	for _, e := range s.executions {
		all = append(all, e.readSnapshot())
	}
	slices.SortFunc(all, func(a, b model.ExecutionSnapshot) int { return cmp.Compare(a.ID, b.ID) })
	return all, eventID
}

func (s *scheduler) View(id string, read func(model.ExecutionSnapshot, *model.RunState)) error {
	e, err := s.find(id)
	if err != nil {
		return err
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	read(e.currentSnapshot(), &e.runState)
	return nil
}

func (s *scheduler) Wait(ctx context.Context, id string) (model.ExecutionSnapshot, error) {
	e, err := s.find(id)
	if err != nil {
		return model.ExecutionSnapshot{}, err
	}
	select {
	case <-e.done:
		return e.readSnapshot(), e.err
	case <-ctx.Done():
		return model.ExecutionSnapshot{}, ctx.Err() //nolint:wrapcheck // the caller's own context ended: its error as it is
	}
}

// Refuses every later Schedule, cancels the unfinished executions and waits for them. Each call waits again, so a
// later Stop waits for the runs an earlier one, cut short by its ctx, left running. The first call closes the API
// event bus, even when its ctx ends first.
func (s *scheduler) Stop(ctx context.Context) error {
	s.mu.Lock()
	first := !s.stopping
	s.stopping = true
	executions := slices.Collect(maps.Values(s.executions))
	s.mu.Unlock()
	if first {
		defer s.apiEvents.Close()
	}
	for _, e := range executions {
		_, _ = e.requestCancel()
	}
	for _, e := range executions {
		select {
		case <-e.done:
		case <-ctx.Done():
			return fmt.Errorf("wait for execution %s: %w", e.snapshot.ID, ctx.Err())
		}
	}
	return nil
}

func (s *scheduler) RemoveProject(string, func() error) error {
	return errNotImplemented
}

func (s *scheduler) Subscribe(from string, accept func(model.APIEvent) bool) *event.Subscription[model.APIEvent] {
	opts := []event.SubscribeOption[model.APIEvent]{event.WithBuffer[model.APIEvent](subscriberBuffer)}
	if accept != nil {
		opts = append(opts, event.WithFilter(accept))
	}
	return s.apiEvents.Subscribe(from, opts...)
}
