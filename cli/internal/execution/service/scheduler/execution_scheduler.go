// Package scheduler holds many executions in memory and runs each through the Runner it is given.
package scheduler

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/oklog/ulid/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/store"
	"github.com/raitonbl/sauron/cli/pkg/event"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

const (
	replaySize    = 4096
	sweepInterval = time.Hour
)

var errNotStarted = errors.New("scheduler: start")

type schedulerParams struct {
	fx.In
	Runner service.Runner
	Encode service.APIEventEncoder
	Cfg    config.Configuration
	// Runs each execution's run; it never queues, so the scheduler has no bound of its own.
	AppPondPool pond.Pool `name:"appPondPool"`
	Logger      *zap.Logger
	// Nil outside serve: only its graph keeps executions.
	Store *store.Store `optional:"true"`
}

// Lock order: project, scheduler, execution, the API event bus's turn.
type scheduler struct {
	mu         sync.RWMutex
	executions map[string]*execution
	// One per project name ever scheduled or removed, under mu. shortcut: never shrinks; one mutex per name.
	projectLocks        map[string]*sync.Mutex
	stopping            bool
	runner              service.Runner
	encode              service.APIEventEncoder
	apiEvents           *event.Bus[model.APIEvent]
	now                 func() time.Time
	submitToAppPondPool func(task func()) error
	// nil on the command line: nothing is kept, recovered or pruned.
	store  *store.Store
	cache  config.ExecutionCache
	logger *zap.Logger
	// Closed by the first Stop, which ends the hourly sweep.
	sweepStopped chan struct{}
}

func newScheduler(in schedulerParams) *scheduler {
	return &scheduler{
		executions:          map[string]*execution{},
		projectLocks:        map[string]*sync.Mutex{},
		runner:              in.Runner,
		encode:              in.Encode,
		apiEvents:           event.New[model.APIEvent](event.WithReplay(replaySize)),
		now:                 time.Now,
		submitToAppPondPool: in.AppPondPool.Go,
		store:               in.Store,
		cache:               in.Cfg.Web.ExecutionCache,
		logger:              in.Logger,
		sweepStopped:        make(chan struct{}),
	}
}

func (s *scheduler) publish(c model.ExecutionChange) {
	s.apiEvents.Publish(s.encode(c))
}

// The run outlives ctx: only Cancel and Stop end it. Every Schedule of a project runs under its lock, from the
// conflict check through the execution's folder and spec.Open to its registration, so a RemoveProject sees the
// execution as soon as it could read the project.
func (s *scheduler) Schedule(ctx context.Context, spec service.ExecutionSpec) (model.ExecutionSnapshot, error) {
	selection, err := model.ParseSelection(spec.Scenarios)
	if err != nil {
		return model.ExecutionSnapshot{}, fmt.Errorf("scheduler: %w", err)
	}
	defer s.lockProject(spec.Project)()
	if err := s.refusal(spec); err != nil {
		return model.ExecutionSnapshot{}, err
	}
	id := ulid.Make().String()
	dir, err := s.makeFolder(spec.Project, id)
	if err != nil {
		return model.ExecutionSnapshot{}, err
	}
	var src *service.ProjectSource
	if spec.Open != nil {
		if src, err = spec.Open(ctx, dir); err != nil {
			return model.ExecutionSnapshot{}, errors.Join(fmt.Errorf("scheduler: open the project: %w", err), s.deleteFolder(spec.Project, id))
		}
	}
	// Undoes what Schedule did so far when it refuses.
	refuse := func(err error) (model.ExecutionSnapshot, error) {
		return model.ExecutionSnapshot{}, errors.Join(err, closeSource(src), s.deleteFolder(spec.Project, id))
	}
	if dir != "" && spec.ReportDirectory == "" {
		spec.ReportDirectory = filepath.Join(dir, "report")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return refuse(service.ErrShuttingDown)
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	now := s.now().UTC()
	if spec.Date.IsZero() {
		spec.Date = now
	}
	e := s.newExecution(model.ExecutionSnapshot{
		ID:                        id,
		Name:                      spec.Name,
		Path:                      spec.Path,
		Project:                   spec.Project,
		Commit:                    spec.Commit,
		Ref:                       spec.Ref,
		Scenarios:                 slices.Clone(spec.Scenarios),
		NumberOfFeatures:          spec.NumberOfFeatures,
		NumberOfSelectedScenarios: spec.NumberOfSelectedScenarios,
		ReportDirectory:           spec.ReportDirectory,
		Parameters:                maps.Clone(spec.Parameters),
		PresetParameters:          maps.Clone(spec.PresetParameters),
		MaximumConcurrency:        spec.MaximumConcurrency,
		Tags:                      slices.Clone(spec.Tags),
		Description:               spec.Description,
		State:                     model.ExecutionStateStarting,
		CreationDate:              now,
	}, cancel)
	if err := s.save(e); err != nil {
		cancel()
		return refuse(err)
	}
	s.executions[e.snapshot.ID] = e
	created := e.announceCreated()
	plan := service.RunPlan{
		ID:                 e.snapshot.ID,
		Name:               spec.Name,
		Path:               spec.Path,
		Source:             src,
		Selection:          selection,
		ReportDirectory:    spec.ReportDirectory,
		Drain:              e.drain,
		Parameters:         maps.Clone(spec.Parameters),
		PresetParameters:   maps.Clone(spec.PresetParameters),
		Date:               spec.Date,
		MaximumConcurrency: spec.MaximumConcurrency,
	}
	// Refused only while the graph stops: the execution is announced, so it ends errored.
	if err := s.submitToAppPondPool(func() { s.run(runCtx, e, plan, spec.Observers) }); err != nil {
		cancel()
		e.finish(errors.Join(fmt.Errorf("%w: %w", errNotStarted, err), closeSource(src)))
		s.logIfUnsaved(e)
	}
	return created, nil
}

func (s *scheduler) newExecution(snapshot model.ExecutionSnapshot, cancel context.CancelFunc) *execution {
	return &execution{
		snapshot:       snapshot,
		cancel:         cancel,
		drain:          make(chan struct{}),
		done:           make(chan struct{}),
		publish:        s.publish,
		lastAPIEventID: s.apiEvents.LastID,
		now:            s.now,
	}
}

// "" without a store.
func (s *scheduler) makeFolder(project, id string) (string, error) {
	if s.store == nil {
		return "", nil
	}
	dir, err := s.store.Make(project, id)
	if err != nil {
		return "", fmt.Errorf("scheduler: %w", err)
	}
	return dir, nil
}

func (s *scheduler) deleteFolder(project, id string) error {
	if s.store == nil {
		return nil
	}
	if err := s.store.Delete(project, id); err != nil {
		return fmt.Errorf("scheduler: %w", err)
	}
	return nil
}

// Frees the folders deleteFolder moved aside; it takes no lock, so it never holds up the scheduler.
func (s *scheduler) purge() {
	if s.store == nil {
		return
	}
	if err := s.store.Purge(); err != nil {
		s.logger.Warn("purge the deleted executions", zap.Error(err))
	}
}

// Writes the execution's record as it now is.
func (s *scheduler) save(e *execution) error {
	if s.store == nil {
		return nil
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if err := s.store.Save(store.Record{Execution: e.snapshotLocked(), Run: &e.runState}); err != nil {
		return fmt.Errorf("scheduler: %w", err)
	}
	return nil
}

// An unsaved final record stays on disk as it was created, so the next start marks it interrupted.
func (s *scheduler) logIfUnsaved(e *execution) {
	if err := s.save(e); err != nil {
		s.logger.Warn("save a finished execution", zap.String("execution.id", e.readSnapshot().ID), zap.Error(err))
	}
}

// Stopping, or the spec's conflicts.
func (s *scheduler) refusal(spec service.ExecutionSpec) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping {
		return service.ErrShuttingDown
	}
	if conflicts := s.conflicts(spec.Project, spec.Name, spec.ReportDirectory); len(conflicts) > 0 {
		return &model.ConflictError{Conflicts: conflicts}
	}
	return nil
}

func (s *scheduler) run(ctx context.Context, e *execution, plan service.RunPlan, observers []service.Observer) {
	bus := event.New[model.Event]()
	var err error
	for _, consume := range append([]service.Observer{e.consume}, observers...) {
		if _, err = bus.Attach(s.submitToAppPondPool, consume); err != nil {
			err = fmt.Errorf("%w: %w", errNotStarted, err)
			break
		}
	}
	if err == nil {
		plan.Events = bus
		err = s.runner.Run(ctx, plan)
	}
	// A run refused before it published anything, or never started, never closed the bus.
	bus.Close()
	bus.Wait()
	e.cancel()
	// Under the lock, so no Remove deletes the execution's folder between its end and its final save.
	s.mu.Lock()
	e.finish(errors.Join(err, closeSource(plan.Source)))
	s.logIfUnsaved(e)
	s.mu.Unlock()
	if s.store != nil {
		project := e.readSnapshot().Project
		s.prune(func(p string) bool { return p == project })
	}
}

func closeSource(src *service.ProjectSource) error {
	if src == nil {
		return nil
	}
	if err := src.Close(); err != nil {
		return fmt.Errorf("scheduler: close the project: %w", err)
	}
	return nil
}

func (s *scheduler) Conflicts(project, name string) ([]error, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping {
		return nil, service.ErrShuttingDown
	}
	return s.conflicts(project, name, ""), nil
}

// Lists the name's clash first; the caller holds the lock. A name clashes with every execution of the project in
// memory; a report directory the caller gave must be empty or missing.
func (s *scheduler) conflicts(project, name, reportDirectory string) []error {
	var out []error
	for _, e := range s.executions {
		if snapshot := e.readSnapshot(); name != "" && snapshot.Project == project && snapshot.Name == name {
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

// Moves the execution's folder out of the store first, so a failed move leaves the execution listed and the delete
// can be retried. The folder's bytes are purged after the unlock, before Remove returns; a failed purge is only logged
// and the next one retries. A report directory the caller gave stays on disk.
func (s *scheduler) Remove(id string) error {
	s.mu.Lock()
	e, ok := s.executions[id]
	if !ok {
		s.mu.Unlock()
		return service.ErrExecutionNotFound
	}
	err := s.removeLocked(e)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	s.purge()
	return nil
}

func (s *scheduler) removeLocked(e *execution) error {
	last := e.readSnapshot()
	if !last.State.Finished() {
		return service.ErrExecutionNotFinished
	}
	if err := s.deleteFolder(last.Project, last.ID); err != nil {
		return err
	}
	delete(s.executions, last.ID)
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
	read(e.snapshotLocked(), &e.runState)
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
	if first {
		close(s.sweepStopped)
	}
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

// Each subscription buffers as many events as the ring replays, so a burst such as a run's start never drops a client
// before its reconnect could have recovered them.
func (s *scheduler) Subscribe(from string, accept func(model.APIEvent) bool) *event.Subscription[model.APIEvent] {
	opts := []event.SubscribeOption[model.APIEvent]{event.WithBuffer[model.APIEvent](replaySize)}
	if accept != nil {
		opts = append(opts, event.WithFilter(accept))
	}
	return s.apiEvents.Subscribe(from, opts...)
}
