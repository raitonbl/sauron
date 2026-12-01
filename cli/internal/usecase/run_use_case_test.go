package usecase

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
	"github.com/raitonbl/sauron/cli/internal/service/scheduler"
	"github.com/raitonbl/sauron/cli/pkg/event"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

func TestRunUseCaseExecute(t *testing.T) {
	const id = "01JDZ8AAAAAAAAAAAAAAAAAAAA"
	cfg := config.Configuration{Parameters: map[string]string{"ENV": "staging"}, Concurrency: 2}
	final := service.ExecutionSnapshot{ID: id, State: service.ExecutionStateComplete}
	passed := RunResult{ExecutionID: id, FinalState: service.ExecutionStateComplete}
	conflict := &service.ConflictError{Conflicts: []error{fs.ErrDirNotEmpty}}
	// The execution's own ctx never ends, and the wait outlasts the act.
	waits := func(m *servicemock.MockBasedExecutionService, final service.ExecutionSnapshot, err error) {
		m.On("Wait", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Done() == nil }), id).
			Run(func(mock.Arguments) { time.Sleep(time.Minute) }).Return(final, err).Once()
	}
	nothing := func(context.CancelFunc, chan struct{}) {}
	tests := []struct {
		name        string
		scheduleErr error
		act         func(cancel context.CancelFunc, drain chan struct{})
		setup       func(m *servicemock.MockBasedExecutionService)
		want        RunResult
		wantErrs    []error
		wantMsg     string
	}{
		{name: "schedules the request with the configuration's parameters and concurrency, and returns what ran",
			act:   nothing,
			setup: func(m *servicemock.MockBasedExecutionService) { waits(m, final, nil) },
			want:  passed},
		{name: "returns what ran with the runner's error, wrapped once",
			act:   nothing,
			setup: func(m *servicemock.MockBasedExecutionService) { waits(m, final, errBoom) },
			want:  passed, wantErrs: []error{errBoom}, wantMsg: "run: boom"},
		{name: "a conflict refuses the run before anything waits",
			scheduleErr: conflict,
			act:         nothing,
			setup:       func(*servicemock.MockBasedExecutionService) {},
			wantErrs:    []error{conflict, fs.ErrDirNotEmpty}, wantMsg: "run: not empty"},
		{name: "a drain drains the execution once and the run goes on",
			act: func(_ context.CancelFunc, drain chan struct{}) { close(drain) },
			setup: func(m *servicemock.MockBasedExecutionService) {
				m.On("Drain", id).Return(nil).Once()
				waits(m, final, nil)
			},
			want: passed},
		{name: "a cancelled command cancels the execution and still waits for its result",
			act: func(cancel context.CancelFunc, _ chan struct{}) { cancel() },
			setup: func(m *servicemock.MockBasedExecutionService) {
				m.On("Cancel", id).Return(service.ExecutionSnapshot{ID: id, State: service.ExecutionStateCancelling}, nil).Once()
				waits(m, final, context.Canceled)
			},
			want: passed, wantErrs: []error{context.Canceled}, wantMsg: "run: context canceled"},
		{name: "a drain then a cancel drains once, then cancels",
			act: func(cancel context.CancelFunc, drain chan struct{}) {
				close(drain)
				time.Sleep(time.Second)
				cancel()
			},
			setup: func(m *servicemock.MockBasedExecutionService) {
				m.On("Drain", id).Return(nil).Once()
				m.On("Cancel", id).Return(service.ExecutionSnapshot{ID: id, State: service.ExecutionStateCancelling}, nil).Once()
				waits(m, final, context.Canceled)
			},
			want: passed, wantErrs: []error{context.Canceled}, wantMsg: "run: context canceled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A goroutine the use case leaks fails the bubble, and a call with no expectation panics.
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				drain := make(chan struct{})
				observed := false
				observer := func(<-chan event.Envelope[service.Event]) { observed = true }
				var spec service.ExecutionSpec
				executions := &servicemock.MockBasedExecutionService{}
				executions.On("Schedule", mock.Anything, mock.MatchedBy(func(s service.ExecutionSpec) bool {
					return s.Name == "smoke" && s.Path == "collections/smoke" && s.ReportDirectory == "out" &&
						maps.Equal(s.Parameters, cfg.Parameters) && s.MaximumConcurrency == 2 && len(s.Observers) == 1
				})).Run(func(args mock.Arguments) { spec = args.Get(1).(service.ExecutionSpec) }).
					Return(service.ExecutionSnapshot{ID: id}, tt.scheduleErr).Once()
				tt.setup(executions)
				req := RunRequest{Path: "collections/smoke", ReportDirectory: "out", Drain: drain, Observers: []service.Observer{observer}}
				acted := make(chan struct{})
				go func() {
					defer close(acted)
					time.Sleep(time.Second)
					tt.act(cancel, drain)
				}()

				// Act
				got, err := newRunUseCase(runUseCaseParams{Executions: executions, Cfg: cfg, AppPondPool: newAppPondPool()}).Execute(ctx, req)
				<-acted

				// Assert
				executions.AssertExpectations(t)
				assert.Equal(t, tt.want, got)
				require.Len(t, spec.Observers, 1)
				closed := make(chan event.Envelope[service.Event])
				close(closed)
				spec.Observers[0](closed)
				assert.True(t, observed)
				if len(tt.wantErrs) > 0 {
					for _, want := range tt.wantErrs {
						assert.ErrorIs(t, err, want)
					}
					assert.EqualError(t, err, tt.wantMsg)
					return
				}
				require.NoError(t, err)
			})
		})
	}
}

func TestRunUseCaseExecutionName(t *testing.T) {
	wd, err := os.Getwd()
	require.NoError(t, err)
	tests := []struct {
		name string
		req  RunRequest
		want string
	}{
		{name: "the name given", req: RunRequest{Path: "collections/smoke", Name: "nightly"}, want: "nightly"},
		{name: "the last element of the path", req: RunRequest{Path: "collections/smoke/"}, want: "smoke"},
		{name: "the current folder's for .", req: RunRequest{Path: "."}, want: filepath.Base(wd)},
		{name: "the parent folder's for ..", req: RunRequest{Path: "smoke/../.."}, want: filepath.Base(filepath.Dir(wd))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := (&runUseCase{}).executionName(tt.req)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunUseCaseCancelsAndWaitsWhenTheForwardIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		const id = "01JDZ8AAAAAAAAAAAAAAAAAAAA"
		final := service.ExecutionSnapshot{ID: id, State: service.ExecutionStateStopped}
		executions := &servicemock.MockBasedExecutionService{}
		executions.On("Schedule", mock.Anything, mock.Anything).Return(service.ExecutionSnapshot{ID: id}, nil).Once()
		cancelCall := executions.On("Cancel", id).Return(service.ExecutionSnapshot{ID: id, State: service.ExecutionStateCancelling}, nil).Once()
		waitCall := executions.On("Wait", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Done() == nil }), id).
			Return(final, context.Canceled).Once()
		mock.InOrder(cancelCall, waitCall)
		uc := &runUseCase{executions: executions, submitToAppPondPool: func(func()) error { return pond.ErrPoolStopped }}

		// Act
		got, err := uc.Execute(t.Context(), RunRequest{Path: "collections/smoke"})

		// Assert
		executions.AssertExpectations(t)
		assert.Equal(t, RunResult{ExecutionID: id, FinalState: service.ExecutionStateStopped}, got)
		assert.ErrorIs(t, err, pond.ErrPoolStopped)
		assert.ErrorContains(t, err, "run: ")
	})
}

// What the mocks cannot see: the use case composed with the real scheduler and runner.
func TestRunUseCaseThroughTheScheduler(t *testing.T) {
	tests := []struct {
		name    string
		act     func(cancel context.CancelFunc, drain chan struct{})
		want    RunResult
		wantErr error
	}{
		{name: "the drain reaches the runner's plan",
			act:  func(_ context.CancelFunc, drain chan struct{}) { close(drain) },
			want: RunResult{FinalState: service.ExecutionStateComplete}},
		{name: "the cancel reaches the runner, and Execute returns after it",
			act:  func(cancel context.CancelFunc, _ chan struct{}) { cancel() },
			want: RunResult{FinalState: service.ExecutionStateStopped}, wantErr: context.Canceled},
		{name: "the observers have read the closed bus when Execute returns",
			act:  func(_ context.CancelFunc, drain chan struct{}) { close(drain) },
			want: RunResult{FinalState: service.ExecutionStateComplete}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			drain, started := make(chan struct{}), make(chan struct{})
			var returned, readToClose atomic.Bool
			runner := &servicemock.MockBasedRunner{}
			runner.On("Run", mock.Anything, mock.Anything).Return(func(ctx context.Context, plan service.RunPlan) error {
				defer returned.Store(true)
				close(started)
				select {
				case <-plan.Drain:
					plan.Events.Publish(service.RunStartedEvent{RunID: plan.ID})
					plan.Events.Publish(service.RunFinishedEvent{})
					plan.Events.Close()
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
			observer := func(events <-chan event.Envelope[service.Event]) {
				for range events {
				}
				readToClose.Store(true)
			}
			var uc UseCase[RunRequest, RunResult]
			app := fxtest.New(t, baseGraph(config.Configuration{Concurrency: 1}), scheduler.NewFxOption(),
				fx.Supply(fx.Annotate(runner, fx.As(new(service.Runner))), service.APIEventEncoder(encodeExecutionChange)),
				fx.Supply(fx.Annotate(&parametersMock{}, fx.As(new(UseCase[ListCollectionParametersRequest, *ListCollectionParametersResult])))),
				fx.Provide(newRunUseCase), fx.Populate(&uc))
			app.RequireStart()
			defer app.RequireStop()
			req := RunRequest{Path: "collections/smoke", ReportDirectory: filepath.Join(t.TempDir(), "report"), Drain: drain, Observers: []service.Observer{observer}}
			acted := make(chan struct{})
			go func() {
				defer close(acted)
				<-started
				tt.act(cancel, drain)
			}()

			// Act
			got, err := uc.Execute(ctx, req)
			ended, read := returned.Load(), readToClose.Load()
			<-acted

			// Assert
			assert.True(t, ended, "Execute returned before the runner")
			assert.True(t, read, "Execute returned before the observer read the closed bus")
			assert.Equal(t, tt.want.FinalState, got.FinalState)
			assert.NotEmpty(t, got.ExecutionID)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestRunUseCaseChecksACollectionsParameters(t *testing.T) {
	stages := ParameterSchema{Type: config.TypeString, Enum: []any{"dev", "prod"}}
	tests := []struct {
		name    string
		given   map[string]string
		used    []CollectionParameter
		wantMsg string
	}{
		{
			name:  "values the schemas take",
			given: map[string]string{"stage": "dev", "extra": "x"},
			used:  []CollectionParameter{{Name: "stage", NumberOfScenarios: 1, Schema: stages}},
		},
		{
			name:    "a refused value starts no execution",
			given:   map[string]string{"stage": "qa"},
			used:    []CollectionParameter{{Name: "stage", NumberOfScenarios: 1, Schema: stages}, {Name: "version", NumberOfScenarios: 1, Schema: ParameterSchema{Type: config.TypeString}}},
			wantMsg: "the run cannot start: parameters.stage: not one of dev, prod; parameters.version: needs a value",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			path := t.TempDir()
			parameters := &parametersMock{}
			parameters.On("Execute", mock.Anything, ListCollectionParametersRequest{Path: path, unmasked: true}).Return(&ListCollectionParametersResult{Items: tt.used}, nil).Once()
			uc := &runUseCase{parameters: parameters, cfg: config.Configuration{Parameters: tt.given}}

			// Act
			err := uc.checkParameters(t.Context(), path)

			// Assert
			parameters.AssertExpectations(t)
			if tt.wantMsg != "" {
				refused := requireRefusal(t, err, ErrorKindInvalid)
				assert.Equal(t, tt.wantMsg, refused.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestCollectionParameterDefaults(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"smoke/parameters.yaml": "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\nspec:\n" +
			"  stage: {type: string, default: dev}\n  pods: {$ref: replicas, default: 2}\n  version: {type: string}\n  given: {type: string, default: d}\n  blank: {type: string, default: b}\n",
		"smoke/deploy.feature": "Feature: Deploy\n",
		"broken/parameters.yaml": "apiVersion: sauron.raitonbl.github.io/v1alpha1\nkind: Parameters\nspec:\n  stage: {type: integer, default: dev}\n",
	})
	cfg := config.Configuration{Parameters: map[string]string{"given": "g", "blank": " "}, Types: map[string]config.Type{"replicas": {Type: config.TypeInteger}}}
	tests := []struct {
		name string
		path string
		want map[string]string
	}{
		{name: "a collection's defaults fill the parameters not given", path: filepath.Join(dir, "smoke"), want: map[string]string{"stage": "dev", "pods": "2", "given": "g", "blank": "b"}},
		{name: "a feature file's run reads no parameters file", path: filepath.Join(dir, "smoke", "deploy.feature"), want: map[string]string{"given": "g", "blank": " "}},
		{name: "a parameters file with problems declares nothing", path: filepath.Join(dir, "broken"), want: map[string]string{"given": "g", "blank": " "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := CollectionParameterDefaults(tt.path, cfg)

			// Assert
			assert.Equal(t, tt.want, got)
			assert.Equal(t, map[string]string{"given": "g", "blank": " "}, cfg.Parameters, "the configuration's own map is left alone")
		})
	}
}
