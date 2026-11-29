// Package scheduler holds many executions in memory and runs each through the RunnerFactory it is given.
package scheduler

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/oklog/ulid/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

const (
	replaySize       = 4096
	subscriberBuffer = 256
)

// scheduler holds every execution in memory until removed. Lock order: scheduler, execution, level 2's turn.
type scheduler struct {
	mu         sync.RWMutex
	executions map[string]*execution
	stopping   bool
	cfg        config.Configuration
	factory    service.RunnerFactory
	encode     service.EventEncoder
	level2     *event.Bus[service.APIEvent]
	now        func() time.Time
	submit     func(task func()) error
}

type params struct {
	fx.In
	Cfg     config.Configuration
	Factory service.RunnerFactory
	// Encode nil: nothing is published at level 2.
	Encode service.EventEncoder `optional:"true"`
	// Global runs each execution's run; it never queues, so the scheduler has no bound of its own.
	Global pond.Pool `name:"global"`
}

func newScheduler(in params) service.ExecutionService {
	return &scheduler{
		executions: map[string]*execution{},
		cfg:        in.Cfg,
		factory:    in.Factory,
		encode:     in.Encode,
		level2:     event.New[service.APIEvent](event.WithReplay(replaySize)),
		now:        time.Now,
		submit:     in.Global.Go,
	}
}

func (s *scheduler) publish(c service.ExecutionChange) {
	if s.encode != nil {
		s.level2.Publish(s.encode(c))
	}
}

// Schedule's run outlives ctx: only Cancel and Stop end it.
func (s *scheduler) Schedule(ctx context.Context, spec service.ExecutionSpec) (service.ExecutionSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return service.ExecutionSnapshot{}, service.ErrShuttingDown
	}
	if conflicts := s.conflicts(spec.Name, spec.ReportDirectory); len(conflicts) > 0 {
		return service.ExecutionSnapshot{}, &service.ConflictError{Conflicts: conflicts}
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	e := &execution{
		snapshot: service.ExecutionSnapshot{
			ID:                 ulid.Make().String(),
			Name:               spec.Name,
			Path:               spec.Path,
			ReportDirectory:    spec.ReportDirectory,
			Parameters:         maps.Clone(spec.Parameters),
			MaximumConcurrency: spec.MaximumConcurrency,
			State:              service.StateStarting,
			CreationDate:       s.now().UTC(),
		},
		cancel:  cancel,
		drain:   make(chan struct{}),
		done:    make(chan struct{}),
		publish: s.publish,
		lastID:  s.level2.LastID,
		now:     s.now,
	}
	s.executions[e.snapshot.ID] = e
	created := e.announce()
	// Refused only while the graph stops: the execution is announced, so it ends errored.
	if err := s.submit(func() { s.run(runCtx, e, spec) }); err != nil {
		cancel()
		e.finish(nil, fmt.Errorf("scheduler: start: %w", err))
	}
	return created, nil
}

func (s *scheduler) run(ctx context.Context, e *execution, spec service.ExecutionSpec) {
	bus := event.New[service.Event]()
	var (
		result *service.ExecutionResult
		err    error
	)
	for _, consume := range append([]service.Observer{e.consume}, spec.Observers...) {
		if _, err = bus.Attach(s.submit, consume); err != nil {
			err = fmt.Errorf("scheduler: start: %w", err)
			break
		}
	}
	if err == nil {
		cfg := s.cfg
		cfg.Parameters = maps.Clone(spec.Parameters)
		cfg.Concurrency = spec.MaximumConcurrency
		result, err = s.factory(ctx, cfg, service.ExecutionPlan{
			ID:        e.snapshot.ID,
			Name:      spec.Name,
			Path:      spec.Path,
			ReportDir: spec.ReportDirectory,
			Events:    bus,
			Drain:     e.drain,
		})
	}
	// A run refused before it published anything, or never started, never closed the bus.
	bus.Close()
	bus.Wait()
	e.cancel()
	e.finish(result, err)
}

func (s *scheduler) Conflicts(name, reportDirectory string) ([]error, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping {
		return nil, service.ErrShuttingDown
	}
	return s.conflicts(name, reportDirectory), nil
}

// conflicts lists the name's clash first; the caller holds the lock. A name clashes with every
// execution in memory, a report directory only with the unfinished ones.
func (s *scheduler) conflicts(name, reportDirectory string) []error {
	var nameTaken, directoryInUse bool
	for _, e := range s.executions {
		snapshot := e.get()
		nameTaken = nameTaken || (name != "" && snapshot.Name == name)
		directoryInUse = directoryInUse ||
			(reportDirectory != "" && snapshot.ReportDirectory == reportDirectory && !snapshot.State.Finished())
	}
	var out []error
	if nameTaken {
		out = append(out, service.ErrNameTaken)
	}
	switch {
	case directoryInUse:
		out = append(out, service.ErrReportDirectoryInUse)
	case reportDirectory != "":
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
		return nil, service.ErrNotFound
	}
	return e, nil
}

func (s *scheduler) Cancel(id string) (service.ExecutionSnapshot, error) {
	e, err := s.find(id)
	if err != nil {
		return service.ExecutionSnapshot{}, err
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

// Remove leaves the report directory on disk.
func (s *scheduler) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.executions[id]
	if !ok {
		return service.ErrNotFound
	}
	last := e.get()
	if !last.State.Finished() {
		return service.ErrNotFinished
	}
	delete(s.executions, id)
	s.publish(service.ExecutionChange{Kind: service.ExecutionDeleted, Execution: last})
	return nil
}

func (s *scheduler) Get(id string) (service.ExecutionSnapshot, error) {
	e, err := s.find(id)
	if err != nil {
		return service.ExecutionSnapshot{}, err
	}
	return e.get(), nil
}

// List reads the event id before the snapshots, so it is never newer than what they reflect.
func (s *scheduler) List() ([]service.ExecutionSnapshot, string) {
	eventID := s.level2.LastID()
	s.mu.RLock()
	defer s.mu.RUnlock()
	all := make([]service.ExecutionSnapshot, 0, len(s.executions))
	for _, e := range s.executions {
		all = append(all, e.get())
	}
	slices.SortFunc(all, func(a, b service.ExecutionSnapshot) int { return cmp.Compare(a.ID, b.ID) })
	return all, eventID
}

func (s *scheduler) View(id string, read func(service.ExecutionSnapshot, *service.RunState)) error {
	e, err := s.find(id)
	if err != nil {
		return err
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	read(e.current(), &e.state)
	return nil
}

func (s *scheduler) Wait(ctx context.Context, id string) (*service.ExecutionResult, error) {
	e, err := s.find(id)
	if err != nil {
		return nil, err
	}
	select {
	case <-e.done:
		return e.result, e.err
	case <-ctx.Done():
		return nil, ctx.Err() //nolint:wrapcheck // the caller's own context ended: its error as it is
	}
}

// Stop refuses every later Schedule, cancels the unfinished executions and waits for them; level 2
// is closed even when ctx ends first.
func (s *scheduler) Stop(ctx context.Context) error {
	s.mu.Lock()
	s.stopping = true
	executions := slices.Collect(maps.Values(s.executions))
	s.mu.Unlock()
	defer s.level2.Close()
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

func (s *scheduler) Subscribe(from string, accept func(service.APIEvent) bool) *event.Subscription[service.APIEvent] {
	opts := []event.SubscribeOption[service.APIEvent]{event.WithBuffer[service.APIEvent](subscriberBuffer)}
	if accept != nil {
		opts = append(opts, event.WithFilter(accept))
	}
	return s.level2.Subscribe(from, opts...)
}
