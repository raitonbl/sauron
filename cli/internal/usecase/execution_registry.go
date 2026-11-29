package usecase

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// ExecutionLauncher runs one execution in an application graph of its own; the server's cmd supplies it.
type ExecutionLauncher func(ctx context.Context, cfg config.Configuration, req RunRequest) (*RunResult, error)

type CreateExecutionRequest struct {
	Name               string            `json:"name"`
	Path               string            `json:"path"`
	Parameters         map[string]string `json:"parameters"`
	MaximumConcurrency int               `json:"maximumConcurrency"`
	ReportDirectory    string            `json:"reportDirectory"`
}

const eventRingSize = 4096

func newAPIEventBus() *event.Bus[service.APIEvent] {
	return event.New[service.APIEvent](event.WithReplay(eventRingSize))
}

// executionRegistry holds every execution in memory until removed. Lock order: registry, execution, the bus's turn.
type executionRegistry struct {
	mu         sync.RWMutex
	executions map[string]*execution
	stopping   bool
	cfg        config.Configuration
	launcher   ExecutionLauncher
	validate   UseCase[ValidateRequest, *ValidateResult]
	events     *event.Bus[service.APIEvent]
	mask       *config.SecretMask
	now        func() time.Time
}

func newExecutionRegistry(cfg config.Configuration, launcher ExecutionLauncher, validate UseCase[ValidateRequest, *ValidateResult], events *event.Bus[service.APIEvent], mask *config.SecretMask) *executionRegistry {
	return &executionRegistry{
		executions: map[string]*execution{},
		cfg:        cfg,
		launcher:   launcher,
		validate:   validate,
		events:     events,
		mask:       mask,
		now:        time.Now,
	}
}

// create reports every problem at once; the name and the report directory are reserved in the
// step that checks them, so two creates cannot both take them.
func (r *executionRegistry) create(ctx context.Context, req CreateExecutionRequest) (*Execution, error) {
	req, err := normalise(req)
	if err != nil {
		return nil, err
	}
	details, validation, err := r.check(ctx, req)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	if r.stopping {
		r.mu.Unlock()
		return nil, &Error{Kind: ErrorKindUnavailable, Code: CodeShuttingDown, Reason: "the server is shutting down"}
	}
	details = append(details, r.conflicts(req)...)
	if len(details) > 0 {
		r.mu.Unlock()
		return nil, invalidRequest("the execution cannot be created", details, validation)
	}
	id := ulid.Make().String()
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	e := &execution{
		view: Execution{
			ID:                 id,
			Name:               req.Name,
			Path:               req.Path,
			Parameters:         maps.Clone(req.Parameters),
			MaximumConcurrency: req.MaximumConcurrency,
			ReportDirectory:    req.ReportDirectory,
			State:              service.StateStarting,
			CreationDate:       r.now().UTC(),
		},
		cancel: cancel,
		done:   make(chan struct{}),
		events: r.events,
		mask:   r.mask,
		now:    r.now,
	}
	r.executions[id] = e
	r.events.Publish(apiEventOf(id, service.AudienceAll, EventTypeExecutionCreate, executionPayload{Execution: e.snapshot()}))
	view := e.snapshot()
	r.mu.Unlock()

	cfg := r.cfg
	cfg.Parameters = maps.Clone(req.Parameters)
	cfg.Concurrency = req.MaximumConcurrency
	bus := event.New[service.Event]()
	bus.Attach(e.consume)
	run := RunRequest{ID: id, Name: req.Name, Path: req.Path, ReportDir: req.ReportDirectory, Events: bus}
	// The registry's own goroutine, not a pool task: it lasts as long as the execution and never waits for a worker.
	go func() {
		defer cancel()
		result, err := r.launcher(runCtx, cfg, run)
		// A run refused before it published leaves its bus open; the state is final only once every event is folded.
		bus.Close()
		bus.Wait()
		e.finish(result, err)
	}()
	return &view, nil
}

func (r *executionRegistry) find(id string) (*execution, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.executions[id]
	if !ok {
		return nil, notFound("execution", id)
	}
	return e, nil
}

// StopExecutions refuses new executions, cancels every unfinished one, waits for their graphs to stop
// or for ctx, then closes every event subscriber. The server calls it before it stops listening.
type StopExecutions func(ctx context.Context) error

func (r *executionRegistry) cancel(id string, state ExecutionState) (*Execution, error) {
	e, err := r.find(id)
	if err != nil {
		return nil, err
	}
	if state != service.StateCancelling {
		return nil, invalidRequest("the execution cannot be changed",
			[]FieldError{{Field: "state", Code: CodeInvalidStateTransition, Reason: "only CANCELLING can be set"}}, nil)
	}
	// requestCancel changes nothing on a finished execution, so its answer tells the two apart without a race.
	v := e.requestCancel()
	if finished(v.State) {
		return nil, conflict(CodeAlreadyFinished, "the execution has finished")
	}
	return &v, nil
}

// remove leaves the report directory on disk.
func (r *executionRegistry) remove(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.executions[id]
	if !ok {
		return notFound("execution", id)
	}
	if !finished(e.snapshot().State) {
		return conflict(CodeNotFinished, "the execution has not finished")
	}
	delete(r.executions, id)
	r.events.Publish(apiEventOf(id, service.AudienceAll, EventTypeExecutionDelete, executionRefPayload{Execution: executionRef{ID: id}}))
	return nil
}

// stop closes the bus's subscriptions also when ctx ends first; a second call is harmless.
func (r *executionRegistry) stop(ctx context.Context) error {
	r.mu.Lock()
	r.stopping = true
	all := slices.Collect(maps.Values(r.executions))
	r.mu.Unlock()
	defer r.events.Close()
	for _, e := range all {
		e.requestCancel()
	}
	for _, e := range all {
		select {
		case <-e.done:
		case <-ctx.Done():
			return fmt.Errorf("wait for execution %s: %w", e.view.ID, ctx.Err())
		}
	}
	return nil
}

func normalise(req CreateExecutionRequest) (CreateExecutionRequest, error) {
	req.Name = strings.TrimSpace(req.Name)
	for _, p := range []*string{&req.Path, &req.ReportDirectory} {
		if *p == "" {
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return req, fmt.Errorf("resolve %s: %w", *p, err)
		}
		*p = abs
	}
	if req.MaximumConcurrency == 0 {
		req.MaximumConcurrency = 1
	}
	return req, nil
}

// check holds the request's own problems; it reads the collection, so it runs without the lock. Only a
// path that cannot be read is a problem of the request: any other error of the validation is returned.
func (r *executionRegistry) check(ctx context.Context, req CreateExecutionRequest) ([]FieldError, *ValidateResult, error) {
	var details []FieldError
	for _, f := range []struct{ field, value string }{{"name", req.Name}, {"path", req.Path}, {"reportDirectory", req.ReportDirectory}} {
		if f.value == "" {
			details = append(details, FieldError{Field: f.field, Code: CodeInvalidRequest, Reason: "is required"})
		}
	}
	switch limit := config.MaxConcurrency(); {
	case req.MaximumConcurrency < 0:
		details = append(details, FieldError{Field: "maximumConcurrency", Code: CodeInvalidRequest, Reason: "must be at least 1"})
	case req.MaximumConcurrency > limit:
		details = append(details, FieldError{Field: "maximumConcurrency", Code: CodeConcurrencyAboveLimit, Reason: fmt.Sprintf("more than this machine's limit of %d", limit)})
	}
	for _, name := range slices.Sorted(maps.Keys(req.Parameters)) {
		if !config.ValidParameterName(name) {
			details = append(details, FieldError{Field: "parameters." + name, Code: CodeInvalidParameterName, Reason: "letters, digits and underscores only"})
		}
	}
	if req.Path == "" {
		return details, nil, nil
	}
	result, err := r.validate.Execute(ctx, ValidateRequest{Path: req.Path})
	var refusal *Error
	switch {
	case errors.As(err, &refusal) && refusal.Code == CodePathNotFound:
		return append(details, FieldError{Field: "path", Code: CodePathNotFound, Reason: err.Error()}), nil, nil
	case err != nil:
		return nil, nil, err
	case result != nil && !result.Valid():
		return append(details, FieldError{Field: "path", Code: CodeInvalidCollection, Reason: problemFiles(result)}), result, nil
	}
	return details, nil, nil
}

func problemFiles(result *ValidateResult) string {
	n := 0
	for _, f := range result.Feature {
		if len(f.Problem) > 0 {
			n++
		}
	}
	if n == 1 {
		return "1 file has problems"
	}
	return fmt.Sprintf("%d files have problems", n)
}

// conflicts holds the request's clashes with the executions in memory; the caller holds the write lock.
func (r *executionRegistry) conflicts(req CreateExecutionRequest) []FieldError {
	var details []FieldError
	nameTaken, dirInUse := false, false
	for _, e := range r.executions {
		v := e.snapshot()
		nameTaken = nameTaken || (req.Name != "" && v.Name == req.Name)
		dirInUse = dirInUse || (req.ReportDirectory != "" && !finished(v.State) && v.ReportDirectory == req.ReportDirectory)
	}
	if nameTaken {
		details = append(details, FieldError{Field: "name", Code: CodeExecutionNameTaken, Reason: "used by a live execution"})
	}
	switch {
	case dirInUse:
		details = append(details, FieldError{Field: "reportDirectory", Code: CodeReportDirectoryInUse, Reason: "used by a live execution"})
	case req.ReportDirectory != "":
		if d, ok := reportDirectoryProblem(req.ReportDirectory); ok {
			details = append(details, d)
		}
	}
	return details
}

// reportDirectoryProblem accepts a missing or empty directory.
func reportDirectoryProblem(dir string) (FieldError, bool) {
	entries, err := os.ReadDir(dir)
	switch {
	case err == nil && len(entries) == 0, errors.Is(err, os.ErrNotExist):
		return FieldError{}, false
	case err == nil:
		return FieldError{Field: "reportDirectory", Code: CodeReportDirectoryNotEmpty, Reason: "not empty"}, true
	}
	if info, statErr := os.Stat(dir); statErr == nil && !info.IsDir() {
		return FieldError{Field: "reportDirectory", Code: CodeReportDirectoryNotEmpty, Reason: "not a directory"}, true
	}
	return FieldError{Field: "reportDirectory", Code: CodeInvalidRequest, Reason: err.Error()}, true
}

// execution is a subscriber of its run's bus: it folds the run's events. Lock order: execution, then the server bus's turn (e.events); the run's bus holds its own turn while consume takes mu.
type execution struct {
	mu   sync.RWMutex
	view Execution
	// state is the zero value until the run starts.
	state service.RunState
	// started says RunStartedEvent was folded.
	started   bool
	cancelled bool
	cancel    context.CancelFunc
	// done is closed when the launcher has returned.
	done   chan struct{}
	events *event.Bus[service.APIEvent]
	// mask is the server's: every error the execution keeps is masked with it, whatever the launcher masked.
	mask *config.SecretMask
	now  func() time.Time
}

func (e *execution) consume(events <-chan event.Envelope[service.Event]) {
	for env := range events {
		e.notify(env.Event)
	}
}

// notify never blocks on a reader: the bus drops a subscription that does not keep up.
func (e *execution) notify(ev service.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ev = cleanErrors(e.mask, ev)
	change := e.state.Apply(ev)
	id := e.view.ID
	_, runStarted := ev.(service.RunStartedEvent)
	if runStarted && !e.started && e.state.State != "" {
		e.started = true
		e.view.StartDate = utc(e.state.StartDate)
		if e.view.State != service.StateCancelling {
			e.view.State = service.StateRunning
		}
		e.events.Publish(apiEventOf(id, service.AudienceAll, EventTypeExecutionStateChange, executionPayload{Execution: e.current()}))
	}
	if change.ScenarioState {
		for _, sc := range change.Scenarios {
			e.events.Publish(apiEventOf(id, service.AudienceExecution, EventTypeScenarioStateChange, scenarioStatePayloadOf(id, &e.state, sc)))
		}
	}
	if change.Counts && !runStarted {
		e.events.Publish(apiEventOf(id, service.AudienceOverview, EventTypeExecutionAttributeValueChange,
			executionCountsPayload{Execution: executionCounts{ID: id, ScenarioCount: e.state.Count}}))
	}
	if (change.Step != nil || change.Activity) && len(change.Scenarios) > 0 {
		e.events.Publish(apiEventOf(id, service.AudienceExecution, EventTypeScenarioAttributeValueChange,
			scenarioAttributePayloadOf(id, change.Scenarios[0], change.Step, change.Activity)))
	}
}

// cleanErrors masks a step's error and a scenario's, then cuts them to maxErrorBytes; the scenario's
// error that repeats its step's stays the same text, so the fold still sees them as one.
func cleanErrors(mask *config.SecretMask, ev service.Event) service.Event {
	switch e := ev.(type) {
	case service.StepFinishedEvent:
		e.Err = cleanError(mask, e.Err)
		return e
	case service.ScenarioFinishedEvent:
		e.Result.Err = cleanError(mask, e.Result.Err)
		return e
	}
	return ev
}

func cleanError(mask *config.SecretMask, err error) error {
	err = mask.MaskError(err)
	if err != nil && len(err.Error()) > maxErrorBytes {
		return errors.New(cut(err.Error(), maxErrorBytes))
	}
	return err
}

func (e *execution) snapshot() Execution {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.current()
}

// current is a copy of the view with its counts and the bus's last event id; the caller holds the lock.
func (e *execution) current() Execution {
	v := e.view.clone()
	v.ScenarioCount = e.state.Count
	v.EventID = e.events.LastID()
	return v
}

// finish sets the terminal state once the launcher has returned, and closes done.
func (e *execution) finish(result *RunResult, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if finished(e.view.State) {
		return
	}
	switch {
	case e.cancelled:
		e.view.State = service.StateCancelled
	case !e.started || err != nil:
		e.view.State = service.StateErrored
		if err != nil {
			e.view.Error = cut(e.mask.Mask(err.Error()), maxErrorBytes)
		}
	case result != nil && !result.Passed():
		e.view.State = service.StateFailed
	default:
		e.view.State = service.StatePassed
	}
	e.view.CompletionDate = e.now().UTC()
	e.events.Publish(apiEventOf(e.view.ID, service.AudienceAll, EventTypeExecutionStateChange, executionPayload{Execution: e.current()}))
	close(e.done)
}

// requestCancel moves an unfinished execution to CANCELLING and cancels its run; a repeat changes nothing.
func (e *execution) requestCancel() Execution {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cancelled || finished(e.view.State) {
		return e.current()
	}
	e.cancelled = true
	e.view.State = service.StateCancelling
	if e.cancel != nil {
		e.cancel()
	}
	e.events.Publish(apiEventOf(e.view.ID, service.AudienceAll, EventTypeExecutionStateChange, executionPayload{Execution: e.current()}))
	return e.current()
}
