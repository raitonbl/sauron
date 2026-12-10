package usecase

import (
	"cmp"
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
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/discovery"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/service/scheduler"
	"github.com/raitonbl/sauron/cli/pkg/event"
	"github.com/raitonbl/sauron/cli/pkg/fs"
)

func TestRunUseCaseExecute(t *testing.T) {
	const id = "01JDZ8AAAAAAAAAAAAAAAAAAAA"
	cfg := config.Configuration{Parameters: map[string]string{"ENV": "staging"}, Concurrency: 2}
	final := model.ExecutionSnapshot{ID: id, State: model.ExecutionStateComplete}
	passed := RunResult{ExecutionID: id, FinalState: model.ExecutionStateComplete}
	conflict := &model.ConflictError{Conflicts: []error{fs.ErrDirNotEmpty}}
	// The execution's own ctx never ends, and the wait outlasts the act.
	waits := func(m *servicemock.MockBasedExecutionService, final model.ExecutionSnapshot, err error) {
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
				m.On("Cancel", id).Return(model.ExecutionSnapshot{ID: id, State: model.ExecutionStateCancelling}, nil).Once()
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
				m.On("Cancel", id).Return(model.ExecutionSnapshot{ID: id, State: model.ExecutionStateCancelling}, nil).Once()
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
				observer := func(<-chan event.Envelope[model.Event]) { observed = true }
				var spec service.ExecutionSpec
				executions := &servicemock.MockBasedExecutionService{}
				executions.On("Schedule", mock.Anything, mock.MatchedBy(func(s service.ExecutionSpec) bool {
					return s.Name == "smoke" && s.Path == "projects/smoke" && s.ReportDirectory == "out" && s.Open != nil &&
						maps.Equal(s.Parameters, cfg.Parameters) && s.MaximumConcurrency == 2 && len(s.Observers) == 1
				})).Run(func(args mock.Arguments) { spec = args.Get(1).(service.ExecutionSpec) }).
					Return(model.ExecutionSnapshot{ID: id}, tt.scheduleErr).Once()
				tt.setup(executions)
				req := RunRequest{Source: featureFileSource(), Path: "projects/smoke", ReportDirectory: "out", Drain: drain, Observers: []service.Observer{observer}}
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
				closed := make(chan event.Envelope[model.Event])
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
		{name: "the name given", req: RunRequest{Source: projectSource("smoke", nil), Path: "projects/smoke", Name: "nightly"}, want: "nightly"},
		{name: "the project's", req: RunRequest{Source: projectSource("release", nil), Path: "https://example.com/r.git"}, want: "release"},
		{name: "a Git source's sub-path's last element", req: RunRequest{Source: gitSource("https://example.com/r.git", "suites/smoke"), Path: "https://example.com/r.git"}, want: "smoke"},
		{name: "a Git source's URI's last element, without .git", req: RunRequest{Source: gitSource("https://example.com/org/r.git", ""), Path: "https://example.com/org/r.git"}, want: "r"},
		{name: "a Git source's URI with a trailing slash", req: RunRequest{Source: gitSource("https://example.com/org/r/", ""), Path: "https://example.com/org/r/"}, want: "r"},
		{name: "a Git source's scp-like URI", req: RunRequest{Source: gitSource("git@example.com:r.git", ""), Path: "git@example.com:r.git"}, want: "r"},
		{name: "the last element of the path", req: RunRequest{Source: featureFileSource(), Path: "projects/smoke/deploy.feature"}, want: "deploy.feature"},
		{name: "the current folder's for .", req: RunRequest{Source: featureFileSource(), Path: "."}, want: filepath.Base(wd)},
		{name: "the parent folder's for ..", req: RunRequest{Source: featureFileSource(), Path: "smoke/../.."}, want: filepath.Base(filepath.Dir(wd))},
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

// A Git source the command line opened with no project name.
func gitSource(uri, subPath string) *service.ProjectSource {
	return service.NewProjectSource(model.Project{Kind: model.ProjectKindGit, URI: uri, SubPath: subPath}, nil, nil)
}

func TestRunUseCaseCancelsAndWaitsWhenTheForwardIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		const id = "01JDZ8AAAAAAAAAAAAAAAAAAAA"
		final := model.ExecutionSnapshot{ID: id, State: model.ExecutionStateStopped}
		executions := &servicemock.MockBasedExecutionService{}
		executions.On("Schedule", mock.Anything, mock.Anything).Return(model.ExecutionSnapshot{ID: id}, nil).Once()
		cancelCall := executions.On("Cancel", id).Return(model.ExecutionSnapshot{ID: id, State: model.ExecutionStateCancelling}, nil).Once()
		waitCall := executions.On("Wait", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Done() == nil }), id).
			Return(final, context.Canceled).Once()
		mock.InOrder(cancelCall, waitCall)
		uc := &runUseCase{executions: executions, submitToAppPondPool: func(func()) error { return pond.ErrPoolStopped }}

		// Act
		got, err := uc.Execute(t.Context(), RunRequest{Source: featureFileSource(), Path: "projects/smoke"})

		// Assert
		executions.AssertExpectations(t)
		assert.Equal(t, RunResult{ExecutionID: id, FinalState: model.ExecutionStateStopped}, got)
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
			want: RunResult{FinalState: model.ExecutionStateComplete}},
		{name: "the cancel reaches the runner, and Execute returns after it",
			act:  func(cancel context.CancelFunc, _ chan struct{}) { cancel() },
			want: RunResult{FinalState: model.ExecutionStateStopped}, wantErr: context.Canceled},
		{name: "the observers have read the closed bus when Execute returns",
			act:  func(_ context.CancelFunc, drain chan struct{}) { close(drain) },
			want: RunResult{FinalState: model.ExecutionStateComplete}},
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
					plan.Events.Publish(model.RunStartedEvent{RunID: plan.ID})
					plan.Events.Publish(model.RunFinishedEvent{})
					plan.Events.Close()
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})
			observer := func(events <-chan event.Envelope[model.Event]) {
				for range events {
				}
				readToClose.Store(true)
			}
			var uc appusecase.UseCase[RunRequest, RunResult]
			app := fxtest.New(t, baseGraph(config.Configuration{Concurrency: 1}), scheduler.NewFxOption(),
				fx.Supply(fx.Annotate(runner, fx.As(new(service.Runner))), service.APIEventEncoder(encodeExecutionChange)),
				discovery.NewFxOption(), fx.Provide(newRunUseCase), fx.Populate(&uc))
			app.RequireStart()
			defer app.RequireStop()
			req := RunRequest{Source: featureFileSource(), Path: "projects/smoke", ReportDirectory: filepath.Join(t.TempDir(), "report"), Drain: drain, Observers: []service.Observer{observer}}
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

// What a feature file's run reads: no project name, no index.
func featureFileSource() *service.ProjectSource {
	return service.NewProjectSource(model.Project{}, nil, nil)
}

func projectSource(name string, parameters map[string]config.Parameter) *service.ProjectSource {
	return service.NewProjectSource(model.Project{Name: name, Commit: testCommit, Parameters: parameters}, nil, nil)
}

func TestRunUseCaseSchedulesTheSource(t *testing.T) {
	// Arrange
	src := projectSource("smoke", nil)
	executions := &servicemock.MockBasedExecutionService{}
	var spec service.ExecutionSpec
	executions.On("Schedule", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { spec = args.Get(1).(service.ExecutionSpec) }).
		Return(model.ExecutionSnapshot{}, errBoom).Once()
	discovery := &servicemock.MockBasedDiscoveryService{}
	discovery.On("Discover", mock.Anything, src).Return(nil, nil).Once()
	uc := newRunUseCase(runUseCaseParams{Executions: executions, Discovery: discovery, AppPondPool: newAppPondPool()})

	// Act
	_, err := uc.Execute(t.Context(), RunRequest{Source: src, Path: "https://example.com/smoke.git", Scenario: []string{"a.feature:X"}})
	opened, openErr := spec.Open(t.Context(), "")

	// Assert
	require.ErrorIs(t, err, errBoom)
	discovery.AssertExpectations(t)
	assert.Equal(t, "smoke", spec.Project)
	assert.Equal(t, testCommit, spec.Commit)
	assert.Equal(t, []string{"a.feature:X"}, spec.Scenarios)
	assert.Equal(t, "https://example.com/smoke.git", spec.Path)
	require.NoError(t, openErr)
	assert.Same(t, src, opened)
}

func TestRunUseCaseRefusesARunWithNoSource(t *testing.T) {
	// Arrange
	executions := &servicemock.MockBasedExecutionService{}

	// Act
	_, err := (&runUseCase{executions: executions}).Execute(t.Context(), RunRequest{Path: "smoke"})

	// Assert
	require.ErrorIs(t, err, errNoSource)
	executions.AssertNotCalled(t, "Schedule", mock.Anything, mock.Anything)
}

func TestRunUseCaseChecksAProjectsParameters(t *testing.T) {
	stages := map[string]config.Parameter{"stage": {Type: config.Type{Type: config.TypeString, Enum: []any{"dev", "prod"}}}}
	tests := []struct {
		name     string
		source   *service.ProjectSource
		scenario []string
		given    map[string]string
		features []testFeature
		wantMsg  string
	}{
		{
			name:   "a feature file's run checks none",
			source: featureFileSource(),
			given:  map[string]string{"stage": "qa"},
		},
		{
			name:     "values the schemas take",
			given:    map[string]string{"stage": "dev", "extra": "x"},
			features: []testFeature{{file: "deploy.feature", steps: []string{"{{ .Parameters.stage }}"}}},
		},
		{
			name:     "a refused value starts no execution",
			given:    map[string]string{"stage": "qa"},
			features: []testFeature{{file: "deploy.feature", steps: []string{"{{ .Parameters.stage }} {{ .Parameters.version }}"}}},
			wantMsg:  "the run cannot start: parameters.stage: not one of dev, prod; parameters.version: needs a value",
		},
		{
			name:     "a selection that does not parse starts no execution",
			scenario: []string{"a/b/c.feature"},
			wantMsg:  `the run cannot start: scenario: "a/b/c.feature": a feature file's name, or a folder of the project and the name, / separated`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := RunRequest{Source: cmp.Or(tt.source, projectSource("smoke", stages)), Scenario: tt.scenario}
			discovery, parser := featureMocks(tt.features, nil)
			uc := &runUseCase{reader: projectReader{parser: parser, discovery: discovery}, cfg: config.Configuration{Parameters: tt.given}}

			// Act
			err := uc.checkParameters(t.Context(), req)

			// Assert
			if tt.wantMsg != "" {
				refused := requireRefusal(t, err, appusecase.ErrorKindInvalid)
				assert.Equal(t, tt.wantMsg, refused.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestRunUseCaseChecksEachPresetsParameters(t *testing.T) {
	const feature = "Feature: Deploy\n  Scenario: Local\n    Given {{ .Parameters.stage }}\n\n  @sauron_preset_prod\n  Scenario: Prod\n    Given {{ .Parameters.stage }}\n"
	stages := map[string]config.Parameter{"stage": {Type: config.Type{Type: config.TypeString, Enum: []any{"dev", "prod"}}}}
	prod := map[string]model.Preset{"prod": {File: "prod.preset.yaml"}}
	tests := []struct {
		name    string
		presets map[string]model.Preset
		cfg     config.Configuration
		wantMsg string
	}{
		{
			name: "each scenario reads its own values", presets: prod,
			cfg: config.Configuration{Parameters: map[string]string{"stage": "dev"}, PresetParameters: map[string]map[string]string{"prod": {"stage": "prod"}}},
		},
		{
			name: "a preset's refused value names the preset", presets: prod,
			cfg:     config.Configuration{Parameters: map[string]string{"stage": "dev"}, PresetParameters: map[string]map[string]string{"prod": {"stage": "qa"}}},
			wantMsg: `the run cannot start: parameters.stage: preset "prod": not one of dev, prod`,
		},
		{
			name: "the scenarios with no preset still need their values", presets: prod,
			cfg:     config.Configuration{PresetParameters: map[string]map[string]string{"prod": {"stage": "prod"}}},
			wantMsg: "the run cannot start: parameters.stage: needs a value",
		},
		{
			name: "a tag that names no preset reads the shared values",
			cfg:  config.Configuration{Parameters: map[string]string{"stage": "dev"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"smoke/deploy.feature": feature})
			root, err := os.OpenRoot(filepath.Join(dir, "smoke"))
			require.NoError(t, err)
			src := service.NewProjectSource(model.Project{Name: "smoke", Parameters: stages, Presets: tt.presets}, root, nil)
			t.Cleanup(func() { _ = src.Close() })
			discovery, parser := featureServices(t)
			uc := &runUseCase{reader: projectReader{parser: parser, discovery: discovery}, cfg: tt.cfg}

			// Act
			err = uc.checkParameters(t.Context(), RunRequest{Source: src})

			// Assert
			if tt.wantMsg != "" {
				refused := requireRefusal(t, err, appusecase.ErrorKindInvalid)
				assert.Equal(t, tt.wantMsg, refused.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}
