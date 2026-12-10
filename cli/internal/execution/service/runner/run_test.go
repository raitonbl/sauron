package runner

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/runner/report"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

func startAndFinish(traceID string) func(mock.Arguments) {
	return func(args mock.Arguments) {
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				scenario := model.SourcedPickle{Source: f.Source, Pickle: p}
				s.Publish(model.ScenarioStartedEvent{Scenario: scenario, TraceID: traceID, At: time.Now()})
				s.Publish(model.ScenarioFinishedEvent{Result: model.ScenarioResult{Scenario: scenario, Outcome: model.OutcomePassed}, At: time.Now()})
			}
		}
	}
}

func TestRunOpensTelemetryFilesOnlyWithAReport(t *testing.T) {
	tests := []struct {
		name string
		// "" for no report.
		reportDir func(root string) string
		setup     func(router *MockBasedTraceFileRouter, reportDir string)
		wantFiles assert.ValueAssertionFunc
	}{
		{
			name: "no report, no router call", reportDir: func(string) string { return "" },
			setup: func(*MockBasedTraceFileRouter, string) {}, wantFiles: assert.Nil,
		},
		{
			name: "a report opens the run's files", reportDir: func(root string) string { return filepath.Join(root, "out") },
			setup: func(router *MockBasedTraceFileRouter, reportDir string) {
				router.On("Open", "", reportDir).Return(nil).Once()
			},
			wantFiles: assert.NotNil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := []model.FeatureFile{godogFeature(t, "deploy.feature", reportDeployFeature)}
			reportDir := tt.reportDir(t.TempDir())
			router := &MockBasedTraceFileRouter{}
			router.Test(t)
			tt.setup(router, reportDir)
			var got suite
			mockedSuiteRunner := &MockBasedSuiteRunner{}
			mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				got = args.Get(1).(suite)
				startAndFinish(reportTraceID)(args)
			}).Return(nil).Once()
			bus, _ := recordingBus()
			plan := service.RunPlan{ReportDirectory: reportDir, Events: bus}
			appPondPool := newAppPondPool()
			r, err := (&planRunner{runner: mockedSuiteRunner, plugins: noPlugins(), build: reportBuildInfo, cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), traceFiles: router, scenarioPondPool: appPondPool.NewSubpool(4), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites(features), plan)
			require.NoError(t, err)

			// Act
			err = r.execute(t.Context())

			// Assert
			require.NoError(t, err)
			require.NoError(t, r.close())
			mockedSuiteRunner.AssertExpectations(t)
			router.AssertExpectations(t)
			tt.wantFiles(t, got.TelemetryFiles)
		})
	}
}

func TestRunJoinsTheTelemetryFilesError(t *testing.T) {
	requireUnremovable(t)
	tests := []struct {
		name string
		// Runs once the report holds the run's start, before the scenario's events.
		beforeScenario func(reportDir string)
		assert         func(t *testing.T, err error, reportDir string)
	}{
		{
			name:           "the run's files cannot be opened",
			beforeScenario: func(string) {},
			assert: func(t *testing.T, err error, reportDir string) {
				assert.EqualError(t, err, "runner: report: permission denied")
				overview := readFile(t, filepath.Join(reportDir, "overview.yaml"))
				assert.Regexp(t, `(?m)^state: COMPLETE$`, overview)
				assert.NotContains(t, overview, "permission denied")
			},
		},
		{
			name:           "the report and the files both fail",
			beforeScenario: func(reportDir string) { _ = os.Chmod(reportDir, 0o000) },
			assert: func(t *testing.T, err error, _ string) {
				require.ErrorIs(t, err, fs.ErrPermission)
				lines := strings.Split(err.Error(), "\n")
				require.Len(t, lines, 2)
				assert.Contains(t, lines[0], "runner: report: write: ", "the report's error comes first")
				assert.Equal(t, "runner: report: permission denied", lines[1])
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := []model.FeatureFile{godogFeature(t, "deploy.feature", reportDeployFeature)}
			reportDir := filepath.Join(t.TempDir(), "out")
			t.Cleanup(func() { _ = os.Chmod(reportDir, 0o700) })
			router := &MockBasedTraceFileRouter{}
			router.Test(t)
			router.On("Open", "", reportDir).Return(errOpen).Once()
			mockedSuiteRunner := &MockBasedSuiteRunner{}
			mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				tt.beforeScenario(reportDir)
				startAndFinish(reportTraceID)(args)
			}).Return(nil).Once()
			bus, events := recordingBus()
			plan := service.RunPlan{ReportDirectory: reportDir, Events: bus}
			appPondPool := newAppPondPool()
			r, err := (&planRunner{runner: mockedSuiteRunner, plugins: noPlugins(), build: reportBuildInfo, cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), traceFiles: router, scenarioPondPool: appPondPool.NewSubpool(4), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites(features), plan)
			require.NoError(t, err)

			// Act
			startErr := r.execute(t.Context())
			err = r.close()

			// Assert
			require.NoError(t, startErr)
			require.ErrorIs(t, err, errOpen)
			require.NoError(t, os.Chmod(reportDir, 0o700))
			tt.assert(t, err, reportDir)
			results := resultsOf(events())
			require.Len(t, results, 1)
			assert.Equal(t, model.OutcomePassed, results[0].Outcome)
			router.AssertExpectations(t)
		})
	}
}

func runEvents(t *testing.T, ctx context.Context, features []model.FeatureFile, plan service.RunPlan, run func(mock.Arguments)) []model.Event {
	t.Helper()
	mockedSuiteRunner := &MockBasedSuiteRunner{}
	mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(run).Return(nil).Maybe()
	bus, events := recordingBus()
	plan.Events = bus
	appPondPool := newAppPondPool()
	r, err := (&planRunner{runner: mockedSuiteRunner, plugins: noPlugins(), build: reportBuildInfo, cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), traceFiles: &MockBasedTraceFileRouter{}, scenarioPondPool: appPondPool.NewSubpool(4), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites(features), plan)
	require.NoError(t, err)
	_ = r.execute(ctx)
	require.NoError(t, r.close())
	return events()
}

func TestRunSuitesCarryTheGroup(t *testing.T) {
	// Arrange
	grouped := func(g string) string {
		return "@sauron_group_" + g + "\nFeature: x\n  Scenario: a\n    Given a\n"
	}
	features := parseAll(t, [][2]string{
		{"a.feature", grouped("a")}, {"b.feature", grouped("b")}, {"c.feature", "Feature: x\n  Scenario: a\n    Given a\n"},
	})
	var (
		mu     sync.Mutex
		suites []suite
	)

	// Act
	runEvents(t, t.Context(), features, newTestPlan(t, "projects/smoke", ""), func(args mock.Arguments) {
		mu.Lock()
		defer mu.Unlock()
		suites = append(suites, args.Get(1).(suite))
	})

	// Assert
	groups := make([]string, 0, len(suites))
	for _, s := range suites {
		groups = append(groups, s.Group)
		assert.NotNil(t, s.Publish, "suite %q", s.Group)
	}
	slices.Sort(groups)
	assert.Equal(t, []string{"", "a", "b"}, groups)
}

func TestRunSuitesRecoverAPanic(t *testing.T) {
	tests := []struct {
		name    string
		panic   any
		wantErr []error
	}{
		{name: "a panic in a suite runner fails the run with an error", panic: "boom", wantErr: []error{pond.ErrPanic}},
		{name: "a panic with an error keeps that error", panic: errBoom, wantErr: []error{pond.ErrPanic, errBoom}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				grouped := func(g string) string {
					return "@sauron_group_" + g + "\nFeature: x\n  Scenario: a\n    Given a\n"
				}
				features := parseAll(t, [][2]string{{"a.feature", grouped("a")}, {"b.feature", grouped("b")}})
				appPondPool := pond.NewPool(0, pond.WithoutPanicRecovery())
				var ran atomic.Int32
				mockedSuiteRunner := &MockBasedSuiteRunner{}
				mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					if args.Get(1).(suite).Group == "a" {
						panic(tt.panic)
					}
					ran.Add(1)
				}).Return(nil).Twice()
				bus, events := recordingBus()
				plan := service.RunPlan{Events: bus}
				r, err := (&planRunner{runner: mockedSuiteRunner, plugins: noPlugins(), build: reportBuildInfo, cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), traceFiles: &MockBasedTraceFileRouter{}, scenarioPondPool: appPondPool.NewSubpool(4), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites(features), plan)
				require.NoError(t, err)

				// Act
				err = r.execute(t.Context())
				closeErr := r.close()

				// Assert
				require.NoError(t, closeErr)
				for _, want := range tt.wantErr {
					require.ErrorIs(t, err, want)
				}
				assert.ErrorContains(t, err, "runner: task panicked: boom, ")
				assert.Equal(t, int32(1), ran.Load(), "the other suite ran")
				got := events()
				require.NotEmpty(t, got)
				require.IsType(t, model.RunFinishedEvent{}, got[len(got)-1])
				assert.Equal(t, err, got[len(got)-1].(model.RunFinishedEvent).Err)
			})
		})
	}
}

// More groups than CPUs: the suites pool is unbounded, so every suite still starts at once.
func TestRunSuitesStartTogether(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		n := runtime.GOMAXPROCS(0) + 2
		files := make([][2]string, 0, n)
		for i := range n {
			files = append(files, [2]string{fmt.Sprintf("g%d.feature", i), fmt.Sprintf("@sauron_group_g%d\n%s", i, minimal)})
		}
		features := parseAll(t, files)
		appPondPool := newAppPondPool()
		suitePool := appPondPool.NewSubpool(0)
		release := make(chan struct{})
		var started atomic.Int32
		mockedSuiteRunner := &MockBasedSuiteRunner{}
		mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			started.Add(1)
			<-release
		}).Return(nil).Times(n)
		bus, _ := recordingBus()
		plan := service.RunPlan{Events: bus}
		r, err := (&planRunner{runner: mockedSuiteRunner, plugins: noPlugins(), build: reportBuildInfo, cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), traceFiles: &MockBasedTraceFileRouter{}, scenarioPondPool: appPondPool.NewSubpool(4), suitePondPool: suitePool, submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites(features), plan)
		require.NoError(t, err)
		done := make(chan error, 1)

		// Act
		go func() { done <- r.execute(t.Context()) }()
		synctest.Wait()
		gotStarted, gotRunning := started.Load(), suitePool.RunningWorkers()
		close(release)
		err = <-done

		// Assert
		assert.Equal(t, int32(n), gotStarted)
		assert.Equal(t, int64(n), gotRunning, "the suites are tasks of the pool handed in")
		require.NoError(t, err)
		require.NoError(t, r.close())
		mockedSuiteRunner.AssertExpectations(t)
	})
}

// A bubble fails when a goroutine is still blocked at its end.
func TestRunAdmissionRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		features := []model.FeatureFile{newFeature(t, "smoke.feature", minimal)}
		appPondPool := pond.NewPool(0, pond.WithoutPanicRecovery())
		mockedSuiteRunner := &MockBasedSuiteRunner{}
		bus, events := recordingBus()
		plan := service.RunPlan{Events: bus}
		r, err := (&planRunner{runner: mockedSuiteRunner, plugins: noPlugins(), build: reportBuildInfo, cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), traceFiles: &MockBasedTraceFileRouter{}, scenarioPondPool: appPondPool.NewSubpool(4), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites(features), plan)
		require.NoError(t, err)
		r.admission.submitToAppPondPool = func(func()) error { return pond.ErrPoolStopped }

		// Act
		err = r.execute(t.Context())
		closeErr := r.close()
		synctest.Wait()

		// Assert
		require.EqualError(t, err, "runner: admission: pool stopped")
		require.ErrorIs(t, err, pond.ErrPoolStopped)
		require.NoError(t, closeErr)
		got := events()
		require.Len(t, got, 2)
		assert.IsType(t, model.RunStartedEvent{}, got[0])
		require.IsType(t, model.RunFinishedEvent{}, got[1])
		assert.Equal(t, err, got[1].(model.RunFinishedEvent).Err)
		assert.Empty(t, bus.Publish(model.RunDrainingEvent{}), "the run closed the bus it published on")
		mockedSuiteRunner.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
	})
}

func runStartedOf(t *testing.T, events []model.Event) model.RunStartedEvent {
	t.Helper()
	require.NotEmpty(t, events)
	started, ok := events[0].(model.RunStartedEvent)
	require.True(t, ok, "the first event is RunStartedEvent")
	return started
}

func TestRunStartedCarriesThePlan(t *testing.T) {
	const release = "01JDZ8K3V7Q2M4N6P8R0S2T4V6"
	tests := []struct {
		name     string
		plan     service.RunPlan
		wantID   string
		wantName string
	}{
		{
			name: "the plan's id and name", plan: service.RunPlan{ID: release, Name: "Release check", Path: "projects/smoke", Events: event.New[model.Event]()},
			wantID: release, wantName: "Release check",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			deploy := newFeature(t, "deploy.feature", "Feature: Deploy\n  Ships the build.\n\n  Scenario: Deploys on tag\n    Given a tag\n    Then it ships\n")
			smoke := newFeature(t, "smoke.feature", "Feature: Smoke\n\n  Scenario: Answers\n    Given it is up\n")
			wantPath, err := filepath.Abs(tt.plan.Path)
			require.NoError(t, err)

			// Act
			events := runEvents(t, t.Context(), []model.FeatureFile{deploy, smoke}, tt.plan, func(mock.Arguments) {})

			// Assert
			got := runStartedOf(t, events)
			assert.Equal(t, tt.wantID, got.RunID)
			assert.Equal(t, tt.wantName, got.Name)
			assert.True(t, filepath.IsAbs(got.Path))
			assert.Equal(t, wantPath, got.Path)
			assert.Equal(t, []model.Feature{
				{ID: deploy.ID, Name: "Deploy", Description: "Ships the build.", Source: deploy.Source},
				{ID: smoke.ID, Name: "Smoke", Source: smoke.Source},
			}, got.Features)
			require.Len(t, got.Scenarios, 2)
			assert.Equal(t, deploy.ID, got.Scenarios[0].FeatureID)
			assert.Equal(t, deploy.Pickles[0].Id, got.Scenarios[0].Pickle.Id)
			assert.Equal(t, []int64{5, 6}, got.Scenarios[0].StepLines)
			assert.Equal(t, "deploy/Deploys-on-tag", got.Scenarios[0].Directory)
			assert.Equal(t, smoke.ID, got.Scenarios[1].FeatureID)
			assert.Equal(t, smoke.Pickles[0].Id, got.Scenarios[1].Pickle.Id)
			assert.Equal(t, []int64{4}, got.Scenarios[1].StepLines)
			assert.Equal(t, "smoke/Answers", got.Scenarios[1].Directory)
		})
	}
}

func runAnnouncements(events []model.Event) []string {
	var got []string
	for _, e := range events {
		switch e.(type) {
		case model.RunDrainingEvent:
			got = append(got, "RunDrainingEvent")
		case model.RunCancellingEvent:
			got = append(got, "RunCancellingEvent")
		case model.RunFinishedEvent:
			got = append(got, "RunFinishedEvent")
		}
	}
	return got
}

func TestRunAnnouncesCancel(t *testing.T) {
	tests := []struct {
		name string
		// Run in turn: before ahead of the run's start, during inside its suite.
		before, during func(cancel, closeDrain func())
		want           []string
	}{
		{
			name: "cancel while running", before: func(func(), func()) {},
			during: func(cancel, _ func()) { cancel() },
			want:   []string{"RunCancellingEvent", "RunFinishedEvent"},
		},
		{
			name: "drain then cancel", before: func(func(), func()) {},
			during: func(cancel, closeDrain func()) { closeDrain(); cancel() },
			want:   []string{"RunDrainingEvent", "RunCancellingEvent", "RunFinishedEvent"},
		},
		{
			name: "finished without a cancel", before: func(func(), func()) {}, during: func(func(), func()) {},
			want: []string{"RunFinishedEvent"},
		},
		{
			name: "drain closed before the start, then cancel", before: func(cancel, closeDrain func()) { closeDrain(); cancel() },
			during: func(func(), func()) {},
			want:   []string{"RunDrainingEvent", "RunCancellingEvent", "RunFinishedEvent"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := []model.FeatureFile{newFeature(t, "smoke.feature", "Feature: Smoke\n\n  Scenario: Answers\n    Given it is up\n")}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			drain := make(chan struct{})
			closeDrain := func() { close(drain) }
			tt.before(cancel, closeDrain)

			// Act
			events := runEvents(t, ctx, features, service.RunPlan{Drain: drain}, func(mock.Arguments) { tt.during(cancel, closeDrain) })

			// Assert
			assert.Equal(t, tt.want, runAnnouncements(events))
			assert.IsType(t, model.RunFinishedEvent{}, events[len(events)-1], "no event follows RunFinishedEvent")
		})
	}
}

// A concurrency of 0, which a configuration built without Load holds, is 1, never the pool's whole size.
func TestNewRunSlots(t *testing.T) {
	tests := []struct {
		concurrency int
		want        int
		wantErr     error
	}{
		{concurrency: 0, want: 1},
		{concurrency: 1, want: 1},
		{concurrency: 2, want: 2},
		{concurrency: 4, want: 4},
		{concurrency: 5, wantErr: config.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("concurrency %d", tt.concurrency), func(t *testing.T) {
			// Arrange
			features := []model.FeatureFile{
				newFeature(t, "u.feature", minimal),
				newFeature(t, "a.feature", "@sauron_group_a\n"+minimal),
				newFeature(t, "b.feature", "@sauron_group_b\n"+minimal),
			}
			cfg := config.Configuration{Concurrency: tt.concurrency}
			root := pond.NewPool(4)
			defer root.StopAndWait()
			appPondPool := newAppPondPool()

			// Act
			r, err := (&planRunner{runner: &MockBasedSuiteRunner{}, plugins: noPlugins(), cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: &MockBasedTraceFileRouter{}, scenarioPondPool: root, suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites(features), service.RunPlan{Events: event.New[model.Event]()})

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, r)
				return
			}
			require.NoError(t, err)
			defer func() { require.NoError(t, r.close()) }()
			suites := r.suites(t.Context())
			assert.Equal(t, tt.want, r.slots.MaxConcurrency())
			require.Len(t, suites, 3)
			for _, s := range suites {
				assert.Same(t, r.slots, s.Slots, s.TagFilter)
				want := 1
				if strings.HasPrefix(s.TagFilter, "~") {
					want = tt.want
				}
				assert.Equal(t, want, s.Concurrency, s.TagFilter)
			}
		})
	}
}

// A long-lived scenarios pool must not keep one child context per execution.
func TestRunCloseEndsSlots(t *testing.T) {
	// Arrange
	cfg := config.Configuration{Concurrency: 1}
	root := pond.NewPool(2)
	defer root.StopAndWait()
	appPondPool := newAppPondPool()
	r, err := (&planRunner{runner: &MockBasedSuiteRunner{}, plugins: noPlugins(), cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: &MockBasedTraceFileRouter{}, scenarioPondPool: root, suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}).newRun((&planRunner{}).planSuites([]model.FeatureFile{newFeature(t, "u.feature", minimal)}), service.RunPlan{Events: event.New[model.Event]()})
	require.NoError(t, err)
	require.NoError(t, r.slots.Context().Err())

	// Act
	err = r.close()

	// Assert
	require.NoError(t, err)
	assert.ErrorIs(t, r.slots.Context().Err(), context.Canceled)
	assert.NoError(t, root.Context().Err())
}

// Counts the scenarios between their Before and After hooks, the span a slot covers, not the events the buses deliver.
func blockingSteps(release <-chan struct{}) (initializer service.ScenarioInitializer, running func() (now, peak int)) {
	var (
		mu        sync.Mutex
		now, peak int
	)
	initializer = func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
			mu.Lock()
			defer mu.Unlock()
			now++
			peak = max(peak, now)
			return ctx, nil
		})
		sc.Step(`^blocks$`, func() { <-release })
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			mu.Lock()
			defer mu.Unlock()
			now--
			return ctx, nil
		})
	}
	return initializer, func() (int, int) {
		mu.Lock()
		defer mu.Unlock()
		return now, peak
	}
}

func TestRunsShareTheRoot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		two := "Feature: x\n  Scenario: one\n    Given blocks\n  Scenario: two\n    Given blocks\n"
		dir := writeFiles(t, map[string]string{"first/a.feature": two, "second/b.feature": two})
		root := pond.NewPool(1)
		release := make(chan struct{})
		blocking, running := blockingSteps(release)
		record, events := recordEvents()
		cfg := config.Configuration{Concurrency: 1}
		discovery, parser := realDiscovery()
		appPondPool := newAppPondPool()
		svc := &planRunner{
			parser: parser, discovery: discovery, runner: newGodogSuiteRunner(zap.NewNop(), noopTracer, blocking),
			plugins: noPlugins(), cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: acceptingFiles(), scenarioPondPool: root, suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go,
		}
		recorded := make([]func() ([]model.Scenario, []model.ScenarioResult), 2)
		errs := make([]error, 2)
		var runs sync.WaitGroup

		// Act
		for i, project := range []string{"first", "second"} {
			// a bus is one run's: each run closes its own.
			var plan service.RunPlan
			plan, recorded[i] = newRecordingPlan(t, filepath.Join(dir, project), "")
			attachTo(plan.Events, record)
			runs.Go(func() {
				errs[i] = svc.Run(t.Context(), plan)
			})
		}
		synctest.Wait()
		started := 0
		for _, e := range events() {
			if _, ok := e.(model.RunStartedEvent); ok {
				started++
			}
		}
		first, _ := running()
		for range 4 {
			synctest.Wait()
			now, _ := running()
			assert.LessOrEqual(t, now, 1, "one scenario at a time across the runs")
			release <- struct{}{}
		}
		runs.Wait()
		synctest.Wait()

		// Assert
		assert.Equal(t, 2, started, "both runs started")
		assert.Equal(t, 1, first, "one scenario started")
		_, peak := running()
		assert.Equal(t, 1, peak, "a scenario starts only once the one before it ended")
		for i := range recorded {
			require.NoError(t, errs[i])
			_, results := recorded[i]()
			require.Len(t, results, 2)
			for _, result := range results {
				assert.Equal(t, model.OutcomePassed, result.Outcome)
			}
		}
		assert.Zero(t, root.RunningWorkers())
	})
}

func TestRunSuitesOverlap(t *testing.T) {
	three := "Feature: x\n  Scenario: one\n    Given works\n  Scenario: two\n    Given works\n  Scenario: three\n    Given works\n"
	for _, concurrency := range []int{1, 2, 4} {
		t.Run(fmt.Sprintf("concurrency %d", concurrency), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, map[string]string{
					"smoke/u.feature": three, "smoke/a.feature": "@sauron_group_a\n" + three, "smoke/b.feature": "@sauron_group_b\n" + three,
				})
				var (
					mu            sync.Mutex
					running, peak int
					groups        = map[string][]string{}
				)
				see := func(p *godog.Scenario, what string) {
					if file := report.FeatureFileBaseName(p.Uri); file != "u" {
						groups[file] = append(groups[file], what+" "+p.Name)
					}
				}
				initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
					sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
						mu.Lock()
						defer mu.Unlock()
						running++
						peak = max(peak, running)
						see(p, "start")
						return ctx, nil
					})
					sc.Step(`^works$`, func() { time.Sleep(10 * time.Second) })
					sc.After(func(ctx context.Context, p *godog.Scenario, _ error) (context.Context, error) {
						mu.Lock()
						defer mu.Unlock()
						running--
						see(p, "end")
						return ctx, nil
					})
				}

				plan, recorded := newRecordingPlan(t, filepath.Join(dir, "smoke"), "")

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), concurrency).Run(t.Context(), plan)

				// Assert
				require.NoError(t, err)
				_, results := recorded()
				require.Len(t, results, 9)
				assert.Equal(t, concurrency, peak, "up to the concurrency at once, never more")
				inOrder := []string{"start one", "end one", "start two", "end two", "start three", "end three"}
				assert.Equal(t, map[string][]string{"a": inOrder, "b": inOrder}, groups)
			})
		})
	}
}

func TestRunEndsBeforeItStarts(t *testing.T) {
	tests := []struct {
		name        string
		end         func(cancel context.CancelFunc, drain chan struct{})
		wantOutcome model.Outcome
		wantReason  model.OutcomeReason
		wantErr     error
	}{
		{
			name: "drained", end: func(_ context.CancelFunc, drain chan struct{}) { close(drain) },
			wantOutcome: model.OutcomeCancelled, wantReason: model.OutcomeReasonDrained, wantErr: errDrained,
		},
		{
			name: "cancelled", end: func(cancel context.CancelFunc, _ chan struct{}) { cancel() },
			wantOutcome: model.OutcomeCancelled, wantErr: context.Canceled,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, map[string]string{
					"smoke/u.feature": minimal, "smoke/g.feature": "@sauron_group_g\n" + minimal,
					"smoke/e.feature": "Feature: e\n  Scenario: empty\n",
				})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				drain := make(chan struct{})
				tt.end(cancel, drain)
				var bound atomic.Int32
				initializer := func(service.FeatureWorkDirFunc, service.ActivityReporter, *godog.ScenarioContext) { bound.Add(1) }
				plan, recorded := newRecordingPlan(t, filepath.Join(dir, "smoke"), "")
				plan.Drain = drain
				events := recordOn(plan.Events)

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 2).Run(ctx, plan)

				// Assert
				require.NoError(t, err)
				_, results := recorded()
				require.Len(t, results, 3)
				for _, result := range results {
					assert.Equal(t, tt.wantOutcome, result.Outcome)
					assert.Equal(t, tt.wantReason, result.Reason)
					assert.ErrorIs(t, result.Err, tt.wantErr)
				}
				assert.Empty(t, startedOf(events()))
				assert.Zero(t, bound.Load())
			})
		})
	}
}

func passingSteps(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Step(`^a$`, func() {})
}

func TestRunReturnsAfterItsSubscribers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		dir := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given a\n"})
		bus, events := recordingBus()
		var slow []model.Event
		attachTo(bus, func(e model.Event) {
			time.Sleep(time.Second)
			slow = append(slow, e)
		})

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, passingSteps), 2).
			Run(t.Context(), withSource(t, service.RunPlan{Path: filepath.Join(dir, "smoke"), Events: bus}))

		// Assert
		require.NoError(t, err)
		require.Len(t, resultsOf(events()), 2)
		require.NotEmpty(t, slow)
		assert.IsType(t, model.RunFinishedEvent{}, slow[len(slow)-1])
		assert.Len(t, slow, len(events()), "the slow subscriber read every event")
		assert.Empty(t, bus.Publish(model.RunDrainingEvent{}), "the run closed the bus it published on")
	})
}

// A bubble fails when a goroutine is still blocked at its end.
func TestRunRefusedLeavesNoSubscriber(t *testing.T) {
	notEmpty := map[string]string{"smoke/a.feature": minimal, "out/old.txt": "another run's"}
	noBus := func() (*event.Bus[model.Event], func(*testing.T)) { return nil, func(*testing.T) {} }
	openBus := func() (*event.Bus[model.Event], func(*testing.T)) {
		bus, events := recordingBus()
		return bus, func(t *testing.T) {
			probe := model.RunDrainingEvent{}
			id := bus.Publish(probe)
			bus.Close()
			bus.Wait()
			assert.NotEmpty(t, id, "the bus is still open")
			assert.Equal(t, []model.Event{probe}, events(), "the run published nothing")
		}
	}
	accepting := func(appPondPool pond.Pool) func(func()) error { return appPondPool.Go }
	tests := []struct {
		name        string
		files       map[string]string
		concurrency int
		// Makes the plan's bus and what is asserted of it once the run was refused.
		bus     func() (*event.Bus[model.Event], func(*testing.T))
		submit  func(appPondPool pond.Pool) func(func()) error
		wantErr error
		wantMsg string
	}{
		{name: "report directory not empty", files: notEmpty, concurrency: 2, bus: noBus, submit: accepting,
			wantErr: fs.ErrExist, wantMsg: "runner: report: "},
		{name: "concurrency above the root", files: notEmpty, concurrency: testScenarioPoolSize + 1, bus: noBus, submit: accepting,
			wantErr: config.ErrInvalid, wantMsg: "concurrency 17"},
		{name: "the plan's bus is left open for its owner", files: notEmpty, concurrency: 2, bus: openBus, submit: accepting,
			wantErr: fs.ErrExist, wantMsg: "runner: report: "},
		{
			name: "a refused report subscriber leaves the plan's bus open", files: map[string]string{"smoke/a.feature": minimal}, concurrency: 2, bus: openBus,
			submit:  func(appPondPool pond.Pool) func(func()) error { return refusingAfter(0, appPondPool.Go) },
			wantErr: pond.ErrPoolStopped, wantMsg: "runner: subscribe: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, tt.files)
				mockedSuiteRunner := &MockBasedSuiteRunner{}
				bus, assertBus := tt.bus()
				plan := withSource(t, service.RunPlan{Path: filepath.Join(dir, "smoke"), ReportDirectory: filepath.Join(dir, "out"), Events: bus})
				r, ok := newRunner(mockedSuiteRunner, tt.concurrency).(*planRunner)
				require.True(t, ok)
				submit, running := trackingSubmit(tt.submit(newAppPondPool()))
				r.submitToAppPondPool = submit

				// Act
				err := r.Run(t.Context(), plan)
				synctest.Wait()

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				require.ErrorContains(t, err, tt.wantMsg)
				mockedSuiteRunner.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
				assert.Zero(t, running(), "no subscriber of the run is left on the plan's bus")
				assertBus(t)
				left, globErr := filepath.Glob(filepath.Join(tmp, "sauron-*"))
				require.NoError(t, globErr)
				assert.Empty(t, left, "the run's folder is gone")
			})
		})
	}
}

func TestFeaturesAndScenariosOf(t *testing.T) {
	// Arrange
	deploy := godogFeature(t, "deploy.feature", reportDeployFeature)
	smoke := godogFeature(t, "smoke.feature", reportSmokeFeature)
	type planned struct {
		name, group string
		steps       int
		keywords    []string
	}

	// Act
	_, got := featuresAndScenariosOf([]model.FeatureFile{deploy, smoke})

	// Assert
	described := make([]planned, 0, len(got))
	for _, p := range got {
		described = append(described, planned{name: p.Pickle.Name, group: p.Group, steps: len(p.Pickle.Steps), keywords: p.StepKeywords})
	}
	assert.Equal(t, []planned{
		{name: "Deploys on tag", group: "db", steps: 6, keywords: []string{"Given", "*", "And", "When", "Then", "But"}},
		{name: "Answers on /health", steps: 2, keywords: []string{"Given", "Then"}},
		{name: "Has no steps", keywords: []string{}},
	}, described, "every scenario, by feature file, in the order written, with its group and its steps' keywords")
}
