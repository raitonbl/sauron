package usecase

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
	usecasemock "github.com/raitonbl/sauron/cli/internal/usecase/mock"
)

func TestExecutionFinish(t *testing.T) {
	_, sc := runEvents(t)
	passing := &RunResult{Results: []service.ScenarioResult{{Scenario: sc[0], Outcome: service.OutcomePassed}}}
	failing := &RunResult{Results: []service.ScenarioResult{{Scenario: sc[0], Outcome: service.OutcomeFailed}}}
	tests := []struct {
		name               string
		started, cancelled bool
		result             *RunResult
		err                error
		want               service.State
		wantErr            string
	}{
		{name: "fails before it started", err: errBoom, want: service.StateErrored, wantErr: "boom"},
		{name: "cancelled before it started", cancelled: true, err: context.Canceled, want: service.StateCancelled},
		{name: "cancelled while failing", started: true, cancelled: true, result: failing, want: service.StateCancelled},
		{name: "run error", started: true, result: passing, err: errBoom, want: service.StateErrored, wantErr: "boom"},
		{name: "a scenario failed", started: true, result: failing, want: service.StateFailed},
		{name: "passed", started: true, result: passing, want: service.StatePassed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			bus := newAPIEventBus()
			e := newTestExecution(t, bus)
			if tt.started {
				started, _ := runEvents(t)
				e.notify(started)
			}
			e.cancelled = tt.cancelled
			sub := watch(bus, "", "")

			// Act
			e.finish(tt.result, tt.err)

			// Assert
			got := e.snapshot()
			assert.Equal(t, tt.want, got.State)
			assert.Equal(t, tt.wantErr, got.Error)
			assert.Equal(t, testNow, got.CompletionDate)
			assert.True(t, closed(e.done))
			events, _ := queued(sub)
			require.Len(t, events, 1)
			typ, p := payloadOf(t, events[0])
			assert.Equal(t, EventTypeExecutionStateChange, typ)
			assert.Equal(t, string(tt.want), at(p, "execution.state"))
		})
	}
}

func TestExecutionFinishCutsALongError(t *testing.T) {
	// Arrange
	e := newTestExecution(t, newAPIEventBus())
	long := make([]byte, 3*maxErrorBytes)
	for i := range long {
		long[i] = 'x'
	}

	// Act
	e.finish(nil, errorOf(string(long)))

	// Assert
	assert.Len(t, e.snapshot().Error, maxErrorBytes)
}

type errorOf string

func (e errorOf) Error() string { return string(e) }

func closed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestExecutionRequestCancel(t *testing.T) {
	// Arrange
	bus := newAPIEventBus()
	e := newTestExecution(t, bus)
	calls := 0
	e.cancel = func() { calls++ }
	sub := watch(bus, "", "")

	// Act
	first := e.requestCancel()
	second := e.requestCancel()

	// Assert
	assert.Equal(t, service.StateCancelling, first.State)
	assert.Equal(t, first, second)
	assert.Equal(t, 1, calls)
	events, _ := queued(sub)
	require.Len(t, events, 1)
	_, p := payloadOf(t, events[0])
	assert.Equal(t, "CANCELLING", at(p, "execution.state"))
	assert.Equal(t, events[0].ID, first.EventID)
}

func TestExecutionRunStartedAfterACancelStaysCancelling(t *testing.T) {
	// Arrange
	started, _ := runEvents(t)
	e := newTestExecution(t, newAPIEventBus())
	e.requestCancel()

	// Act
	e.notify(started)

	// Assert
	got := e.snapshot()
	assert.Equal(t, service.StateCancelling, got.State)
	assert.False(t, got.StartDate.IsZero())
}

func TestExecutionSnapshotCarriesTheLastEventID(t *testing.T) {
	// Arrange
	started, _ := runEvents(t)
	bus := newAPIEventBus()
	e := newTestExecution(t, bus)
	e.view.Parameters = map[string]string{"version": "1"}

	// Act
	e.notify(started)
	got := e.snapshot()
	got.Parameters["version"] = "changed"

	// Assert
	assert.NotEmpty(t, got.EventID)
	assert.Equal(t, bus.LastID(), got.EventID)
	assert.Equal(t, 2, got.ScenarioCount.Waiting)
	assert.Equal(t, "1", e.view.Parameters["version"])
}

var validOneFeature = &ValidateResult{State: ValidationOK, Feature: []ValidateFeature{{Path: "deploy.feature", Name: "Deploy", NumberOfScenarios: 1}}}

// launches records what each launch received.
type launches struct {
	mu   sync.Mutex
	cfgs []config.Configuration
	reqs []RunRequest
}

func (l *launches) record(cfg config.Configuration, req RunRequest) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfgs = append(l.cfgs, cfg)
	l.reqs = append(l.reqs, req)
}

func (l *launches) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.reqs)
}

// blockingLauncher runs until its execution is cancelled.
func blockingLauncher(l *launches) ExecutionLauncher {
	return func(ctx context.Context, cfg config.Configuration, req RunRequest) (*RunResult, error) {
		l.record(cfg, req)
		<-ctx.Done()
		return nil, ctx.Err()
	}
}

// newTestRegistry validates every path as one valid feature; on cleanup it cancels every execution and waits for it.
func newTestRegistry(t *testing.T, launcher ExecutionLauncher) (*executionRegistry, *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
	t.Helper()
	validate := &usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]{}
	validate.On("Execute", mock.Anything, mock.Anything).Return(validOneFeature, nil).Maybe()
	r := newExecutionRegistry(config.Configuration{EngineName: "gitlab"}, launcher, validate, newAPIEventBus(), testMask())
	r.now = func() time.Time { return testNow }
	t.Cleanup(func() {
		r.mu.RLock()
		all := slices.Collect(maps.Values(r.executions))
		r.mu.RUnlock()
		for _, e := range all {
			e.requestCancel()
			<-e.done
		}
	})
	return r, validate
}

func answer(validate *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult], result *ValidateResult, err error) {
	validate.ExpectedCalls = nil
	validate.On("Execute", mock.Anything, mock.Anything).Return(result, err)
}

func validCreate(t *testing.T, name string) CreateExecutionRequest {
	t.Helper()
	dir := t.TempDir()
	return CreateExecutionRequest{Name: name, Path: filepath.Join(dir, "features"), ReportDirectory: filepath.Join(dir, "report")}
}

func TestExecutionRegistryCreate(t *testing.T) {
	// Arrange
	l := &launches{}
	r, _ := newTestRegistry(t, blockingLauncher(l))
	sub := watch(r.events, "", "")
	t.Chdir(t.TempDir())
	req := CreateExecutionRequest{
		Name:               "  Release check ",
		Path:               "features",
		Parameters:         map[string]string{"version": "0.1.0"},
		MaximumConcurrency: 4,
		ReportDirectory:    "reports/../reports/release",
	}
	wd, err := os.Getwd()
	require.NoError(t, err)

	// Act
	got, err := r.create(t.Context(), req)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, service.StateStarting, got.State)
	assert.Len(t, got.ID, 26)
	assert.Equal(t, "Release check", got.Name)
	assert.Equal(t, filepath.Join(wd, "features"), got.Path)
	assert.Equal(t, filepath.Join(wd, "reports", "release"), got.ReportDirectory)
	assert.Equal(t, 4, got.MaximumConcurrency)
	assert.Equal(t, testNow, got.CreationDate)
	assert.NotEmpty(t, got.EventID)
	assert.Eventually(t, func() bool { return l.count() == 1 }, time.Second, time.Millisecond)
	run := l.reqs[0]
	assert.NotNil(t, run.Events)
	run.Events = nil
	assert.Equal(t, RunRequest{ID: got.ID, Name: "Release check", Path: got.Path, ReportDir: got.ReportDirectory}, run)
	assert.Equal(t, map[string]string{"version": "0.1.0"}, l.cfgs[0].Parameters)
	assert.Equal(t, 4, l.cfgs[0].Concurrency)
	assert.Equal(t, "gitlab", l.cfgs[0].EngineName)
	assert.Nil(t, r.cfg.Parameters)
	assert.Zero(t, r.cfg.Concurrency)
	events, _ := queued(sub)
	require.Len(t, events, 1)
	typ, p := payloadOf(t, events[0])
	assert.Equal(t, EventTypeExecutionCreate, typ)
	assert.Equal(t, got.ID, at(p, "execution.id"))
	assert.Equal(t, events[0].ID, got.EventID)
}

func TestExecutionRegistryCreateDefaultsConcurrencyToOne(t *testing.T) {
	// Arrange
	l := &launches{}
	r, _ := newTestRegistry(t, blockingLauncher(l))

	// Act
	got, err := r.create(t.Context(), validCreate(t, "Release check"))

	// Assert
	require.NoError(t, err)
	assert.Equal(t, 1, got.MaximumConcurrency)
	assert.Eventually(t, func() bool { return l.count() == 1 }, time.Second, time.Millisecond)
	assert.Equal(t, 1, l.cfgs[0].Concurrency)
}

func TestExecutionRegistryCreateReportsEveryProblem(t *testing.T) {
	limit := config.MaxConcurrency()
	invalid := &ValidateResult{State: ValidationInvalid, Feature: []ValidateFeature{
		{Path: "a.feature", Problem: []ValidateProblem{{Type: ProblemUndefinedStep, Reason: "x"}}},
		{Path: "b.feature"},
		{Path: "c.feature", Problem: []ValidateProblem{{Type: ProblemUndefinedStep, Reason: "y"}}},
	}}
	nameTaken := FieldError{Field: "name", Code: CodeExecutionNameTaken, Reason: "used by a live execution"}
	tests := []struct {
		name string
		// existing is created first; finish cancels it and waits for it.
		existing       func(req CreateExecutionRequest) CreateExecutionRequest
		finish         bool
		arrange        func(t *testing.T, req *CreateExecutionRequest, validate *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult])
		wantKind       ErrorKind
		wantCode       string
		wantDetail     []FieldError
		wantValidation *ValidateResult
	}{
		{
			name: "everything empty",
			arrange: func(_ *testing.T, req *CreateExecutionRequest, _ *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				*req = CreateExecutionRequest{}
			},
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
			wantDetail: []FieldError{
				{Field: "name", Code: CodeInvalidRequest, Reason: "is required"},
				{Field: "path", Code: CodeInvalidRequest, Reason: "is required"},
				{Field: "reportDirectory", Code: CodeInvalidRequest, Reason: "is required"},
			},
		},
		{
			name: "concurrency below one",
			arrange: func(_ *testing.T, req *CreateExecutionRequest, _ *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				req.MaximumConcurrency = -1
			},
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
			wantDetail: []FieldError{{Field: "maximumConcurrency", Code: CodeInvalidRequest, Reason: "must be at least 1"}},
		},
		{
			name: "concurrency above the machine's limit",
			arrange: func(_ *testing.T, req *CreateExecutionRequest, _ *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				req.MaximumConcurrency = limit + 1
			},
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
			wantDetail: []FieldError{{Field: "maximumConcurrency", Code: CodeConcurrencyAboveLimit, Reason: "more than this machine's limit of " + strconv.Itoa(limit)}},
		},
		{
			name: "parameter names",
			arrange: func(_ *testing.T, req *CreateExecutionRequest, _ *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				req.Parameters = map[string]string{"a-b": "1", "9x": "2", "ok": "3"}
			},
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
			wantDetail: []FieldError{
				{Field: "parameters.9x", Code: CodeInvalidParameterName, Reason: "letters, digits and underscores only"},
				{Field: "parameters.a-b", Code: CodeInvalidParameterName, Reason: "letters, digits and underscores only"},
			},
		},
		{
			name: "path not found",
			arrange: func(_ *testing.T, _ *CreateExecutionRequest, validate *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				answer(validate, nil, &Error{Kind: ErrorKindInvalid, Code: CodePathNotFound, Reason: "the path cannot be read", Message: "boom"})
			},
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
			wantDetail: []FieldError{{Field: "path", Code: CodePathNotFound, Reason: "boom"}},
		},
		{
			name: "invalid collection",
			arrange: func(_ *testing.T, _ *CreateExecutionRequest, validate *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				answer(validate, invalid, nil)
			},
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
			wantDetail:     []FieldError{{Field: "path", Code: CodeInvalidCollection, Reason: "2 files have problems"}},
			wantValidation: invalid,
		},
		{
			name:     "name of a running execution",
			existing: func(req CreateExecutionRequest) CreateExecutionRequest { req.ReportDirectory += "-other"; return req },
			wantKind: ErrorKindConflict, wantCode: CodeExecutionNameTaken,
			wantDetail: []FieldError{nameTaken},
		},
		{
			name:     "name of a finished execution",
			existing: func(req CreateExecutionRequest) CreateExecutionRequest { req.ReportDirectory += "-other"; return req },
			finish:   true,
			wantKind: ErrorKindConflict, wantCode: CodeExecutionNameTaken,
			wantDetail: []FieldError{nameTaken},
		},
		{
			name:     "report directory of a running execution",
			existing: func(req CreateExecutionRequest) CreateExecutionRequest { req.Name = "Other"; return req },
			wantKind: ErrorKindConflict, wantCode: CodeReportDirectoryInUse,
			wantDetail: []FieldError{{Field: "reportDirectory", Code: CodeReportDirectoryInUse, Reason: "used by a live execution"}},
		},
		{
			name: "report directory holding a file",
			arrange: func(t *testing.T, req *CreateExecutionRequest, _ *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				require.NoError(t, os.MkdirAll(req.ReportDirectory, 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(req.ReportDirectory, "report.json"), []byte("{}"), 0o644))
			},
			wantKind: ErrorKindConflict, wantCode: CodeReportDirectoryNotEmpty,
			wantDetail: []FieldError{{Field: "reportDirectory", Code: CodeReportDirectoryNotEmpty, Reason: "not empty"}},
		},
		{
			name: "report directory is a file",
			arrange: func(t *testing.T, req *CreateExecutionRequest, _ *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				require.NoError(t, os.WriteFile(req.ReportDirectory, []byte("x"), 0o644))
			},
			wantKind: ErrorKindConflict, wantCode: CodeReportDirectoryNotEmpty,
			wantDetail: []FieldError{{Field: "reportDirectory", Code: CodeReportDirectoryNotEmpty, Reason: "not a directory"}},
		},
		{
			name:     "taken name, invalid collection and concurrency above the limit",
			existing: func(req CreateExecutionRequest) CreateExecutionRequest { req.ReportDirectory += "-other"; return req },
			arrange: func(_ *testing.T, req *CreateExecutionRequest, validate *usecasemock.MockBasedUseCase[ValidateRequest, *ValidateResult]) {
				req.MaximumConcurrency = limit + 1
				answer(validate, invalid, nil)
			},
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
			wantDetail: []FieldError{
				{Field: "maximumConcurrency", Code: CodeConcurrencyAboveLimit, Reason: "more than this machine's limit of " + strconv.Itoa(limit)},
				{Field: "path", Code: CodeInvalidCollection, Reason: "2 files have problems"},
				nameTaken,
			},
			wantValidation: invalid,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			l := &launches{}
			r, validate := newTestRegistry(t, blockingLauncher(l))
			req := validCreate(t, "Release check")
			if tt.existing != nil {
				first, err := r.create(t.Context(), tt.existing(req))
				require.NoError(t, err)
				if tt.finish {
					e, err := r.find(first.ID)
					require.NoError(t, err)
					e.requestCancel()
					<-e.done
				}
				require.Eventually(t, func() bool { return l.count() == 1 }, time.Second, time.Millisecond)
			}
			if tt.arrange != nil {
				tt.arrange(t, &req, validate)
			}
			launched := l.count()
			sub := watch(r.events, "", "")

			// Act
			got, err := r.create(t.Context(), req)

			// Assert
			assert.Nil(t, got)
			var e *Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, tt.wantKind, e.Kind)
			assert.Equal(t, tt.wantCode, e.Code)
			assert.Equal(t, tt.wantDetail, e.Detail)
			assert.Equal(t, tt.wantValidation, e.Validation)
			assert.Equal(t, launched, l.count())
			events, _ := queued(sub)
			assert.Empty(t, events)
		})
	}
}

func TestExecutionRegistryCreateReturnsAValidationFailure(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "context canceled", err: context.Canceled},
		{name: "plain error", err: errBoom},
		{name: "refusal with another code", err: invalid(CodeInvalidRequest, "bad", nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			l := &launches{}
			r, validate := newTestRegistry(t, blockingLauncher(l))
			answer(validate, nil, tt.err)
			req := validCreate(t, "Release check")

			// Act
			got, err := r.create(t.Context(), req)

			// Assert
			assert.Nil(t, got)
			require.ErrorIs(t, err, tt.err)
			if e, ok := errors.AsType[*Error](err); ok {
				assert.Empty(t, e.Detail)
				assert.NotEqual(t, CodePathNotFound, e.Code)
			}
			assert.Equal(t, 0, l.count())
		})
	}
}

func TestExecutionRegistryCreateIsAtomic(t *testing.T) {
	// Arrange
	l := &launches{}
	r, _ := newTestRegistry(t, blockingLauncher(l))
	req := validCreate(t, "Release check")
	const n = 32
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})

	// Act
	for i := range n {
		wg.Go(func() {
			<-start
			_, errs[i] = r.create(t.Context(), req)
		})
	}
	close(start)
	wg.Wait()

	// Assert
	created, conflicts := 0, 0
	for _, err := range errs {
		var e *Error
		switch {
		case err == nil:
			created++
		case errors.As(err, &e) && e.Kind == ErrorKindConflict:
			conflicts++
		}
	}
	assert.Equal(t, 1, created)
	assert.Equal(t, n-1, conflicts)
	assert.Eventually(t, func() bool { return l.count() == 1 }, time.Second, time.Millisecond)
	assert.Never(t, func() bool { return l.count() > 1 }, 20*time.Millisecond, time.Millisecond)
}

func TestExecutionRegistryLifecycle(t *testing.T) {
	started, sc := runEvents(t)
	results := func(outcomes ...service.Outcome) *RunResult {
		out := &RunResult{}
		for i, o := range outcomes {
			out.Results = append(out.Results, service.ScenarioResult{Scenario: sc[i], Outcome: o})
		}
		return out
	}
	run := func(publish func(service.Event), outcomes ...service.Outcome) {
		publish(started)
		for i, o := range outcomes {
			publish(service.ScenarioStartedEvent{Scenario: sc[i], At: atSecond(i + 1)})
			publish(scenarioFinished(sc[i], o, nil, i+2))
		}
	}
	tests := []struct {
		name       string
		launcher   func(publish func(service.Event)) (*RunResult, error)
		want       service.State
		wantError  string
		wantStates []string
	}{
		{
			name:       "launcher fails before RunStartedEvent",
			launcher:   func(func(service.Event)) (*RunResult, error) { return nil, errors.New("plugin npm: did not start") },
			want:       service.StateErrored,
			wantError:  "plugin npm: did not start",
			wantStates: []string{"ERRORED"},
		},
		{
			name: "runs and passes",
			launcher: func(publish func(service.Event)) (*RunResult, error) {
				run(publish, service.OutcomePassed, service.OutcomePassed)
				publish(service.RunFinishedEvent{At: atSecond(5)})
				return results(service.OutcomePassed, service.OutcomePassed), nil
			},
			want:       service.StatePassed,
			wantStates: []string{"RUNNING", "PASSED"},
		},
		{
			name: "runs and fails",
			launcher: func(publish func(service.Event)) (*RunResult, error) {
				run(publish, service.OutcomePassed, service.OutcomeFailed)
				publish(service.RunFinishedEvent{At: atSecond(5)})
				return results(service.OutcomePassed, service.OutcomeFailed), nil
			},
			want:       service.StateFailed,
			wantStates: []string{"RUNNING", "FAILED"},
		},
		{
			name: "run error",
			launcher: func(publish func(service.Event)) (*RunResult, error) {
				publish(started)
				return results(), errBoom
			},
			want:       service.StateErrored,
			wantError:  "boom",
			wantStates: []string{"RUNNING", "ERRORED"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTestRegistry(t, func(_ context.Context, _ config.Configuration, req RunRequest) (*RunResult, error) {
				return tt.launcher(func(e service.Event) { req.Events.Publish(e) })
			})
			sub := watch(r.events, "", "")
			req := validCreate(t, "Release check")

			// Act
			created, err := r.create(t.Context(), req)
			require.NoError(t, err)
			e, err := r.find(created.ID)
			require.NoError(t, err)
			<-e.done

			// Assert
			got := e.snapshot()
			assert.Equal(t, tt.want, got.State)
			assert.Equal(t, tt.wantError, got.Error)
			events, _ := queued(sub)
			assert.Equal(t, tt.wantStates, executionStates(t, events))
			req.ReportDirectory += "-other"
			_, err = r.create(t.Context(), req)
			var refused *Error
			require.ErrorAs(t, err, &refused)
			assert.Equal(t, CodeExecutionNameTaken, refused.Code)
		})
	}
}

func TestExecutionFinishesAfterItsEventsAreFolded(t *testing.T) {
	// Arrange
	started, sc := runEvents(t)
	started.Scenarios = started.Scenarios[:1]
	const changes = 300 // more than a subscription's buffer
	r, _ := newTestRegistry(t, func(_ context.Context, _ config.Configuration, req RunRequest) (*RunResult, error) {
		req.Events.Publish(started)
		req.Events.Publish(service.ScenarioStartedEvent{Scenario: sc[0], At: atSecond(1)})
		for i := range changes {
			req.Events.Publish(service.ScenarioEngineActivityChangedEvent{Scenario: sc[0], Activity: service.EngineActivity{Branch: "b-" + strconv.Itoa(i)}, At: atSecond(2)})
		}
		req.Events.Publish(scenarioFinished(sc[0], service.OutcomePassed, nil, 3))
		req.Events.Publish(service.RunFinishedEvent{At: atSecond(4)})
		return &RunResult{Results: []service.ScenarioResult{{Scenario: sc[0], Outcome: service.OutcomePassed}}}, nil
	})

	// Act
	created, err := r.create(t.Context(), validCreate(t, "Release check"))
	require.NoError(t, err)
	e, err := r.find(created.ID)
	require.NoError(t, err)
	<-e.done

	// Assert
	got := e.snapshot()
	assert.Equal(t, service.StatePassed, got.State)
	assert.Equal(t, 1, got.ScenarioCount.Passed)
	e.mu.RLock()
	defer e.mu.RUnlock()
	folded := slices.Collect(e.state.Scenarios())
	require.Len(t, folded, 1)
	assert.Equal(t, "b-"+strconv.Itoa(changes-1), folded[0].Activity.Branch)
}

func TestCancelWhileTheRunPublishes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		started, sc := runEvents(t)
		publishing := make(chan struct{})
		r, _ := newTestRegistry(t, func(ctx context.Context, _ config.Configuration, req RunRequest) (*RunResult, error) {
			req.Events.Publish(started)
			close(publishing)
			for ctx.Err() == nil {
				req.Events.Publish(service.StepStartedEvent{Scenario: sc[0], Index: 0, At: atSecond(1)})
			}
			return nil, ctx.Err()
		})
		created, err := r.create(t.Context(), validCreate(t, "Release check"))
		require.NoError(t, err)
		e, err := r.find(created.ID)
		require.NoError(t, err)
		<-publishing

		// Act
		_, err = r.cancel(created.ID, service.StateCancelling)
		<-e.done

		// Assert
		require.NoError(t, err)
		assert.Equal(t, service.StateCancelled, e.snapshot().State)
	})
}

// executionStates are the states the ExecutionStateChangeEvents carry, in order.
func executionStates(t *testing.T, events []StreamEvent) []string {
	t.Helper()
	var states []string
	for _, ev := range events {
		if typ, p := payloadOf(t, ev); typ == EventTypeExecutionStateChange {
			states = append(states, at(p, "execution.state").(string))
		}
	}
	return states
}

// createRunning creates an execution with a blocking launcher and waits until the launcher runs.
func createRunning(t *testing.T, r *executionRegistry, l *launches, name string) *execution {
	t.Helper()
	before := l.count()
	created, err := r.create(t.Context(), validCreate(t, name))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return l.count() == before+1 }, time.Second, time.Millisecond)
	e, err := r.find(created.ID)
	require.NoError(t, err)
	return e
}

func TestExecutionRegistryCancel(t *testing.T) {
	tests := []struct {
		name       string
		arrange    func(t *testing.T, r *executionRegistry, l *launches) string
		state      ExecutionState
		wantKind   ErrorKind
		wantCode   string
		wantState  service.State
		wantEvents []string
		wantFinal  service.State
		wantError  string
	}{
		{
			name:     "unknown id",
			arrange:  func(*testing.T, *executionRegistry, *launches) string { return "01ARZ3NDEKTSV4RRFFQ69G5FAV" },
			state:    service.StateCancelling,
			wantKind: ErrorKindNotFound, wantCode: CodeNotFound,
		},
		{
			name: "a state other than CANCELLING",
			arrange: func(t *testing.T, r *executionRegistry, l *launches) string {
				return createRunning(t, r, l, "Release check").view.ID
			},
			state:    service.StatePassed,
			wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest,
		},
		{
			name: "running",
			arrange: func(t *testing.T, r *executionRegistry, l *launches) string {
				e := createRunning(t, r, l, "Release check")
				started, _ := runEvents(t)
				e.notify(started)
				return e.view.ID
			},
			state:      service.StateCancelling,
			wantState:  service.StateCancelling,
			wantEvents: []string{"CANCELLING", "CANCELLED"},
			wantFinal:  service.StateCancelled,
		},
		{
			name: "starting",
			arrange: func(t *testing.T, r *executionRegistry, l *launches) string {
				return createRunning(t, r, l, "Release check").view.ID
			},
			state:      service.StateCancelling,
			wantState:  service.StateCancelling,
			wantEvents: []string{"CANCELLING", "CANCELLED"},
			wantFinal:  service.StateCancelled,
		},
		{
			name: "finished",
			arrange: func(t *testing.T, r *executionRegistry, l *launches) string {
				e := createRunning(t, r, l, "Release check")
				e.requestCancel()
				<-e.done
				return e.view.ID
			},
			state:    service.StateCancelling,
			wantKind: ErrorKindConflict, wantCode: CodeAlreadyFinished,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			l := &launches{}
			r, _ := newTestRegistry(t, blockingLauncher(l))
			id := tt.arrange(t, r, l)
			sub := watch(r.events, r.events.LastID(), "")

			// Act
			got, err := r.cancel(id, tt.state)

			// Assert
			if tt.wantKind != 0 {
				assert.Nil(t, got)
				var e *Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, tt.wantKind, e.Kind)
				assert.Equal(t, tt.wantCode, e.Code)
				if tt.wantKind == ErrorKindInvalid {
					assert.Equal(t, []FieldError{{Field: "state", Code: CodeInvalidStateTransition, Reason: "only CANCELLING can be set"}}, e.Detail)
				}
				events, _ := queued(sub)
				assert.Empty(t, events)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantState, got.State)
			e, err := r.find(id)
			require.NoError(t, err)
			// A repeat changes nothing; it is ALREADY_FINISHED once the run has stopped, which may come first.
			again, err := r.cancel(id, tt.state)
			if err != nil {
				var refused *Error
				require.ErrorAs(t, err, &refused)
				assert.Equal(t, CodeAlreadyFinished, refused.Code)
			} else {
				assert.Equal(t, service.StateCancelling, again.State)
			}
			<-e.done
			final := e.snapshot()
			assert.Equal(t, tt.wantFinal, final.State)
			assert.Equal(t, tt.wantError, final.Error)
			events, _ := queued(sub)
			assert.Equal(t, tt.wantEvents, executionStates(t, events))
		})
	}
}

func TestExecutionRegistryRemove(t *testing.T) {
	tests := []struct {
		name     string
		arrange  func(t *testing.T, r *executionRegistry, l *launches) (string, CreateExecutionRequest)
		wantKind ErrorKind
		wantCode string
	}{
		{
			name: "unknown id",
			arrange: func(*testing.T, *executionRegistry, *launches) (string, CreateExecutionRequest) {
				return "01ARZ3NDEKTSV4RRFFQ69G5FAV", CreateExecutionRequest{}
			},
			wantKind: ErrorKindNotFound, wantCode: CodeNotFound,
		},
		{
			name: "running",
			arrange: func(t *testing.T, r *executionRegistry, l *launches) (string, CreateExecutionRequest) {
				return createRunning(t, r, l, "Release check").view.ID, CreateExecutionRequest{}
			},
			wantKind: ErrorKindConflict, wantCode: CodeNotFinished,
		},
		{
			name: "finished",
			arrange: func(t *testing.T, r *executionRegistry, l *launches) (string, CreateExecutionRequest) {
				req := validCreate(t, "Release check")
				created, err := r.create(t.Context(), req)
				require.NoError(t, err)
				require.Eventually(t, func() bool { return l.count() == 1 }, time.Second, time.Millisecond)
				e, err := r.find(created.ID)
				require.NoError(t, err)
				require.NoError(t, os.MkdirAll(req.ReportDirectory, 0o755))
				e.requestCancel()
				<-e.done
				return created.ID, req
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			l := &launches{}
			r, _ := newTestRegistry(t, blockingLauncher(l))
			id, req := tt.arrange(t, r, l)
			overview := watch(r.events, r.events.LastID(), "")
			scoped := watch(r.events, r.events.LastID(), id)

			// Act
			err := r.remove(id)

			// Assert
			if tt.wantKind != 0 {
				var e *Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, tt.wantKind, e.Kind)
				assert.Equal(t, tt.wantCode, e.Code)
				events, _ := queued(overview)
				assert.Empty(t, events)
				return
			}
			require.NoError(t, err)
			_, err = r.find(id)
			var missing *Error
			require.ErrorAs(t, err, &missing)
			assert.Equal(t, ErrorKindNotFound, missing.Kind)
			for _, sub := range []*event.Subscription[service.APIEvent]{overview, scoped} {
				events, _ := queued(sub)
				require.Len(t, events, 1)
				typ, p := payloadOf(t, events[0])
				assert.Equal(t, EventTypeExecutionDelete, typ)
				assert.Equal(t, map[string]any{"execution": map[string]any{"id": id}}, p)
			}
			assert.DirExists(t, req.ReportDirectory)
			_, err = r.create(t.Context(), req)
			assert.NoError(t, err)
		})
	}
}

func TestExecutionRegistryStop(t *testing.T) {
	t.Run("cancels and waits for every unfinished execution", func(t *testing.T) {
		// Arrange
		l := &launches{}
		r, _ := newTestRegistry(t, blockingLauncher(l))
		running := []*execution{createRunning(t, r, l, "First"), createRunning(t, r, l, "Second")}
		finishedOne := createRunning(t, r, l, "Done")
		finishedOne.requestCancel()
		<-finishedOne.done
		subs := []*event.Subscription[service.APIEvent]{watch(r.events, "", ""), watch(r.events, "", running[0].view.ID)}

		// Act
		err := r.stop(t.Context())

		// Assert
		require.NoError(t, err)
		for _, e := range running {
			assert.True(t, closed(e.done))
			assert.Equal(t, service.StateCancelled, e.snapshot().State)
		}
		_, err = r.create(t.Context(), validCreate(t, "Later"))
		var refused *Error
		require.ErrorAs(t, err, &refused)
		assert.Equal(t, ErrorKindUnavailable, refused.Kind)
		assert.Equal(t, CodeShuttingDown, refused.Code)
		for _, sub := range subs {
			_, open := queued(sub)
			assert.False(t, open)
		}
		assert.NoError(t, r.stop(t.Context()))
	})
	t.Run("a context that ends first", func(t *testing.T) {
		// Arrange
		release := make(chan struct{})
		r, _ := newTestRegistry(t, func(context.Context, config.Configuration, RunRequest) (*RunResult, error) {
			<-release
			return nil, nil
		})
		t.Cleanup(func() { close(release) })
		_, err := r.create(t.Context(), validCreate(t, "Stubborn"))
		require.NoError(t, err)
		sub := watch(r.events, "", "")
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		// Act
		err = r.stop(ctx)

		// Assert
		require.ErrorIs(t, err, context.Canceled)
		_, open := queued(sub)
		assert.False(t, open)
	})
}
