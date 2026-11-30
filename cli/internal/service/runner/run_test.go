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
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/runner/report"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// startAndFinish publishes, as the suite, that each of its scenarios started in the trace
// traceID and passed.
func startAndFinish(traceID string) func(mock.Arguments) {
	return func(args mock.Arguments) {
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				scenario := service.Pickle{Source: f.Source, Pickle: p}
				s.Publish(service.ScenarioStartedEvent{Scenario: scenario, TraceID: traceID, At: time.Now()})
				s.Publish(service.ScenarioFinishedEvent{Result: service.ScenarioResult{Scenario: scenario, Outcome: service.OutcomePassed}, At: time.Now()})
			}
		}
	}
}

func TestRunOpensTelemetryFilesOnlyWithAReport(t *testing.T) {
	tests := []struct {
		name string
		// reportDir is the report's folder under the test's folder root, "" for no report.
		reportDir func(root string) string
		setup     func(router *MockBasedTraceFileRouter, reportDir string)
		// wantFiles checks the telemetry files the suite was handed.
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
			features := []service.FeatureFile{godogFeature(t, "deploy.feature", reportDeployFeature)}
			reportDir := tt.reportDir(t.TempDir())
			router := &MockBasedTraceFileRouter{}
			router.Test(t)
			tt.setup(router, reportDir)
			var got suite
			exec := &MockBasedSuiteRunner{}
			exec.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				got = args.Get(1).(suite)
				startAndFinish(reportTraceID)(args)
			}).Return(nil).Once()
			bus, _ := recordingBus()
			plan := service.RunPlan{ReportDirectory: reportDir, Events: bus}
			appPondPool := newAppPondPool()
			r, err := newRun((&planRunner{}).planSuites(features), plan, nil, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), router, appPondPool.NewSubpool(4), appPondPool.NewSubpool(0), appPondPool.Go)
			require.NoError(t, err)

			// Act
			err = r.start(t.Context())

			// Assert
			require.NoError(t, err)
			require.NoError(t, r.close())
			exec.AssertExpectations(t)
			router.AssertExpectations(t)
			tt.wantFiles(t, got.TelemetryFiles)
		})
	}
}

// TestRunJoinsTheTelemetryFilesError: telemetry files that cannot be opened fail the run when it
// closes, after the report's own error, and neither a scenario nor the run's overview.
func TestRunJoinsTheTelemetryFilesError(t *testing.T) {
	requireLockable(t)
	tests := []struct {
		name string
		// beforeScenario runs once the report holds the run's start, before the scenario's events.
		beforeScenario func(reportDir string)
		assert         func(t *testing.T, err error, reportDir string)
	}{
		{
			name:           "the run's files cannot be opened",
			beforeScenario: func(string) {},
			assert: func(t *testing.T, err error, reportDir string) {
				assert.EqualError(t, err, "execution: report: permission denied")
				overview := readFile(t, filepath.Join(reportDir, "overview.yaml"))
				assert.Regexp(t, `(?m)^state: PASSED$`, overview)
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
				assert.Contains(t, lines[0], "execution: report: write: ", "the report's error comes first")
				assert.Equal(t, "execution: report: permission denied", lines[1])
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			features := []service.FeatureFile{godogFeature(t, "deploy.feature", reportDeployFeature)}
			reportDir := filepath.Join(t.TempDir(), "out")
			t.Cleanup(func() { _ = os.Chmod(reportDir, 0o700) })
			router := &MockBasedTraceFileRouter{}
			router.Test(t)
			router.On("Open", "", reportDir).Return(errOpen).Once()
			exec := &MockBasedSuiteRunner{}
			exec.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				tt.beforeScenario(reportDir)
				startAndFinish(reportTraceID)(args)
			}).Return(nil).Once()
			bus, events := recordingBus()
			plan := service.RunPlan{ReportDirectory: reportDir, Events: bus}
			appPondPool := newAppPondPool()
			r, err := newRun((&planRunner{}).planSuites(features), plan, nil, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), router, appPondPool.NewSubpool(4), appPondPool.NewSubpool(0), appPondPool.Go)
			require.NoError(t, err)

			// Act
			startErr := r.start(t.Context())
			err = r.close()

			// Assert
			require.NoError(t, startErr)
			require.ErrorIs(t, err, errOpen)
			require.NoError(t, os.Chmod(reportDir, 0o700))
			tt.assert(t, err, reportDir)
			results := resultsOf(events())
			require.Len(t, results, 1)
			assert.Equal(t, service.OutcomePassed, results[0].Outcome)
			router.AssertExpectations(t)
		})
	}
}

// runEvents starts a run of features with plan, whose suites run is called for, and gives
// the events published on its bus.
func runEvents(t *testing.T, ctx context.Context, features []service.FeatureFile, plan service.RunPlan, run func(mock.Arguments)) []service.Event {
	t.Helper()
	exec := &MockBasedSuiteRunner{}
	exec.On("Run", mock.Anything, mock.Anything).Run(run).Return(nil).Maybe()
	bus, events := recordingBus()
	plan.Events = bus
	appPondPool := newAppPondPool()
	r, err := newRun((&planRunner{}).planSuites(features), plan, nil, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), &MockBasedTraceFileRouter{}, appPondPool.NewSubpool(4), appPondPool.NewSubpool(0), appPondPool.Go)
	require.NoError(t, err)
	_ = r.start(ctx)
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
	runEvents(t, t.Context(), features, newTestPlan("collections/smoke", ""), func(args mock.Arguments) {
		mu.Lock()
		defer mu.Unlock()
		suites = append(suites, args.Get(1).(suite))
	})

	// Assert
	groups := make([]string, 0, len(suites))
	for _, s := range suites {
		groups = append(groups, s.Group)
		assert.NotNil(t, s.Publish, "suite %q", s.Group)
		assert.NotNil(t, s.FeaturePublisher, "suite %q", s.Group)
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
				exec := &MockBasedSuiteRunner{}
				exec.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					if args.Get(1).(suite).Group == "a" {
						panic(tt.panic)
					}
					ran.Add(1)
				}).Return(nil).Twice()
				bus, events := recordingBus()
				plan := service.RunPlan{Events: bus}
				r, err := newRun((&planRunner{}).planSuites(features), plan, nil, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), &MockBasedTraceFileRouter{}, appPondPool.NewSubpool(4), appPondPool.NewSubpool(0), appPondPool.Go)
				require.NoError(t, err)

				// Act
				err = r.start(t.Context())
				closeErr := r.close()

				// Assert
				require.NoError(t, closeErr)
				for _, want := range tt.wantErr {
					require.ErrorIs(t, err, want)
				}
				assert.ErrorContains(t, err, "execution: task panicked: boom, ")
				assert.Equal(t, int32(1), ran.Load(), "the other suite ran")
				got := events()
				require.NotEmpty(t, got)
				require.IsType(t, service.RunFinishedEvent{}, got[len(got)-1])
				assert.Equal(t, err, got[len(got)-1].(service.RunFinishedEvent).Err)
			})
		})
	}
}

// TestRunSuitesStartTogether runs, in a bubble, more groups than CPUs, each suite blocking until released:
// every suite starts at once, each a task of the suites pool handed to the run.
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
		exec := &MockBasedSuiteRunner{}
		exec.On("Run", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			started.Add(1)
			<-release
		}).Return(nil).Times(n)
		bus, _ := recordingBus()
		plan := service.RunPlan{Events: bus}
		r, err := newRun((&planRunner{}).planSuites(features), plan, nil, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), &MockBasedTraceFileRouter{}, appPondPool.NewSubpool(4), suitePool, appPondPool.Go)
		require.NoError(t, err)
		done := make(chan error, 1)

		// Act
		go func() { done <- r.start(t.Context()) }()
		synctest.Wait()
		gotStarted, gotRunning := started.Load(), suitePool.RunningWorkers()
		close(release)
		err = <-done

		// Assert
		assert.Equal(t, int32(n), gotStarted)
		assert.Equal(t, int64(n), gotRunning, "the suites are tasks of the pool handed in")
		require.NoError(t, err)
		require.NoError(t, r.close())
		exec.AssertExpectations(t)
	})
}

// TestRunAdmissionRefused refuses the run's watcher in a bubble, which fails when a goroutine is
// still blocked at its end: the run still finishes, closes its bus and waits for it.
func TestRunAdmissionRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		features := []service.FeatureFile{newFeature(t, "smoke.feature", minimal)}
		appPondPool := pond.NewPool(0, pond.WithoutPanicRecovery())
		exec := &MockBasedSuiteRunner{}
		bus, events := recordingBus()
		plan := service.RunPlan{Events: bus}
		r, err := newRun((&planRunner{}).planSuites(features), plan, nil, exec, reportBuildInfo, reportConfig(), config.NewSecretMask(reportConfig()), &MockBasedTraceFileRouter{}, appPondPool.NewSubpool(4), appPondPool.NewSubpool(0), appPondPool.Go)
		require.NoError(t, err)
		r.admission.submit = func(func()) error { return pond.ErrPoolStopped }

		// Act
		err = r.start(t.Context())
		closeErr := r.close()
		synctest.Wait()

		// Assert
		require.EqualError(t, err, "execution: admission: pool stopped")
		require.ErrorIs(t, err, pond.ErrPoolStopped)
		require.NoError(t, closeErr)
		got := events()
		require.Len(t, got, 2)
		assert.IsType(t, service.RunStartedEvent{}, got[0])
		require.IsType(t, service.RunFinishedEvent{}, got[1])
		assert.Equal(t, err, got[1].(service.RunFinishedEvent).Err)
		assert.Empty(t, bus.Publish(service.RunDrainingEvent{}), "the run closed the bus it published on")
		exec.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
	})
}

func runStartedOf(t *testing.T, events []service.Event) service.RunStartedEvent {
	t.Helper()
	require.NotEmpty(t, events)
	started, ok := events[0].(service.RunStartedEvent)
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
			name: "the plan's id and name", plan: service.RunPlan{ID: release, Name: "Release check", Path: "collections/smoke", Events: event.New[service.Event]()},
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
			events := runEvents(t, t.Context(), []service.FeatureFile{deploy, smoke}, tt.plan, func(mock.Arguments) {})

			// Assert
			got := runStartedOf(t, events)
			assert.Equal(t, tt.wantID, got.RunID)
			assert.Equal(t, tt.wantName, got.Name)
			assert.True(t, filepath.IsAbs(got.Path))
			assert.Equal(t, wantPath, got.Path)
			assert.Equal(t, []service.Feature{
				{ID: deploy.ID, Name: "Deploy", Description: "Ships the build.", Source: deploy.Source},
				{ID: smoke.ID, Name: "Smoke", Source: smoke.Source},
			}, got.Features)
			require.Len(t, got.Scenarios, 2)
			assert.Equal(t, deploy.ID, got.Scenarios[0].FeatureID)
			assert.Equal(t, deploy.Pickles[0].Id, got.Scenarios[0].Pickle.Id)
			assert.Equal(t, []int64{5, 6}, got.Scenarios[0].Lines)
			assert.Equal(t, "deploy/Deploys-on-tag", got.Scenarios[0].Directory)
			assert.Equal(t, smoke.ID, got.Scenarios[1].FeatureID)
			assert.Equal(t, smoke.Pickles[0].Id, got.Scenarios[1].Pickle.Id)
			assert.Equal(t, []int64{4}, got.Scenarios[1].Lines)
			assert.Equal(t, "smoke/Answers", got.Scenarios[1].Directory)
		})
	}
}

// runAnnouncements keeps the RunDrainingEvent, RunCancellingEvent and RunFinishedEvent of events,
// by type name, in the order sent.
func runAnnouncements(events []service.Event) []string {
	var got []string
	for _, e := range events {
		switch e.(type) {
		case service.RunDrainingEvent:
			got = append(got, "RunDrainingEvent")
		case service.RunCancellingEvent:
			got = append(got, "RunCancellingEvent")
		case service.RunFinishedEvent:
			got = append(got, "RunFinishedEvent")
		}
	}
	return got
}

func TestRunAnnouncesCancel(t *testing.T) {
	tests := []struct {
		name string
		// before runs before the run starts, during inside its suite.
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
			features := []service.FeatureFile{newFeature(t, "smoke.feature", "Feature: Smoke\n\n  Scenario: Answers\n    Given it is up\n")}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			drain := make(chan struct{})
			closeDrain := func() { close(drain) }
			tt.before(cancel, closeDrain)

			// Act
			events := runEvents(t, ctx, features, service.RunPlan{Drain: drain}, func(mock.Arguments) { tt.during(cancel, closeDrain) })

			// Assert
			assert.Equal(t, tt.want, runAnnouncements(events))
			assert.IsType(t, service.RunFinishedEvent{}, events[len(events)-1], "no event follows RunFinishedEvent")
		})
	}
}

// TestNewRunSlots checks the run's subpool and its suites: a concurrency of 0, which a
// configuration built without Load holds, is 1, never the root's whole size.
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
			features := []service.FeatureFile{
				newFeature(t, "u.feature", minimal),
				newFeature(t, "a.feature", "@sauron_group_a\n"+minimal),
				newFeature(t, "b.feature", "@sauron_group_b\n"+minimal),
			}
			cfg := config.Configuration{Concurrency: tt.concurrency}
			root := pond.NewPool(4)
			defer root.StopAndWait()
			appPondPool := newAppPondPool()

			// Act
			r, err := newRun((&planRunner{}).planSuites(features), service.RunPlan{Events: event.New[service.Event]()}, nil, &MockBasedSuiteRunner{}, config.BuildInfo{}, cfg, config.NewSecretMask(cfg), &MockBasedTraceFileRouter{}, root, appPondPool.NewSubpool(0), appPondPool.Go)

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
				assert.Same(t, r.slots, s.Slots, s.Tags)
				want := 1
				if strings.HasPrefix(s.Tags, "~") {
					want = tt.want
				}
				assert.Equal(t, want, s.Concurrency, s.Tags)
			}
		})
	}
}

// TestRunCloseEndsSlots checks that close ends the run's subpool's context, so a long-lived
// root does not keep one child context per execution, and leaves the root's alone.
func TestRunCloseEndsSlots(t *testing.T) {
	// Arrange
	cfg := config.Configuration{Concurrency: 1}
	root := pond.NewPool(2)
	defer root.StopAndWait()
	appPondPool := newAppPondPool()
	r, err := newRun((&planRunner{}).planSuites([]service.FeatureFile{newFeature(t, "u.feature", minimal)}), service.RunPlan{Events: event.New[service.Event]()}, nil, &MockBasedSuiteRunner{}, config.BuildInfo{}, cfg, config.NewSecretMask(cfg), &MockBasedTraceFileRouter{}, root, appPondPool.NewSubpool(0), appPondPool.Go)
	require.NoError(t, err)
	require.NoError(t, r.slots.Context().Err())

	// Act
	err = r.close()

	// Assert
	require.NoError(t, err)
	assert.ErrorIs(t, r.slots.Context().Err(), context.Canceled)
	assert.NoError(t, root.Context().Err())
}

// blockingSteps binds "blocks", which waits for a value of release.
func blockingSteps(release <-chan struct{}) service.ScenarioInitializer {
	return func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^blocks$`, func() { <-release })
	}
}

// runningIn counts the scenarios of events between their ScenarioStartedEvent and their
// ScenarioFinishedEvent, and the most there ever were at once in the order sent.
func runningIn(events []service.Event) (running, peak int) {
	for _, e := range events {
		switch e.(type) {
		case service.ScenarioStartedEvent:
			running++
			peak = max(peak, running)
		case service.ScenarioFinishedEvent:
			running--
		}
	}
	return running, peak
}

// TestRunsShareTheRoot runs, in a bubble, two executions at a concurrency of 1 over a root of
// one worker: both start, and one scenario of the two runs runs at a time.
func TestRunsShareTheRoot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		two := "Feature: x\n  Scenario: one\n    Given blocks\n  Scenario: two\n    Given blocks\n"
		dir := writeFiles(t, map[string]string{"first/a.feature": two, "second/b.feature": two})
		root := pond.NewPool(1)
		release := make(chan struct{})
		record, events := recordEvents()
		cfg := config.Configuration{Concurrency: 1}
		discovery, parser := realDiscovery()
		appPondPool := newAppPondPool()
		svc := &planRunner{
			parser: parser, discovery: discovery, runner: newGodogSuiteRunner(zap.NewNop(), noopTracer, blockingSteps(release)),
			plugins: noPlugins(), cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: acceptingFiles(), scenarioPondPool: root, suitePondPool: appPondPool.NewSubpool(0), submit: appPondPool.Go,
		}
		recorded := make([]func() ([]service.Scenario, []service.ScenarioResult), 2)
		errs := make([]error, 2)
		var runs sync.WaitGroup

		// Act
		for i, collection := range []string{"first", "second"} {
			// a bus is one run's: each run closes its own.
			var plan service.RunPlan
			plan, recorded[i] = newRecordingPlan(filepath.Join(dir, collection), "")
			attachTo(plan.Events, record)
			runs.Go(func() {
				errs[i] = svc.Run(t.Context(), plan)
			})
		}
		synctest.Wait()
		started := 0
		for _, e := range events() {
			if _, ok := e.(service.RunStartedEvent); ok {
				started++
			}
		}
		running, _ := runningIn(events())
		for range 4 {
			synctest.Wait()
			now, _ := runningIn(events())
			assert.LessOrEqual(t, now, 1, "one scenario at a time across the runs")
			release <- struct{}{}
		}
		runs.Wait()
		synctest.Wait()

		// Assert
		assert.Equal(t, 2, started, "both runs started")
		assert.Equal(t, 1, running, "one scenario started")
		_, peak := runningIn(events())
		assert.Equal(t, 1, peak, "each ScenarioStartedEvent after the first follows a ScenarioFinishedEvent")
		for i := range recorded {
			require.NoError(t, errs[i])
			_, results := recorded[i]()
			require.Len(t, results, 2)
			for _, result := range results {
				assert.Equal(t, service.OutcomePassed, result.Outcome)
			}
		}
		assert.Zero(t, root.RunningWorkers())
	})
}

// TestRunSuitesOverlap runs, in a bubble, ungrouped scenarios beside the groups a and b, each
// scenario taking 10s: never more at once than the run's concurrency, and a group's scenarios
// one at a time in the order written.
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
					if file := report.FeatureName(p.Uri); file != "u" {
						groups[file] = append(groups[file], what+" "+p.Name)
					}
				}
				initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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

				plan, recorded := newRecordingPlan(filepath.Join(dir, "smoke"), "")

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

// TestRunEndsBeforeItStarts drains or cancels a run before it starts: every scenario is
// skipped with the cause, none starts and the initializer binds nothing.
func TestRunEndsBeforeItStarts(t *testing.T) {
	tests := []struct {
		name        string
		end         func(cancel context.CancelFunc, drain chan struct{})
		wantOutcome service.Outcome
		wantReason  service.OutcomeReason
		wantErr     error
	}{
		{
			name: "drained", end: func(_ context.CancelFunc, drain chan struct{}) { close(drain) },
			wantOutcome: service.OutcomeSkipped, wantReason: service.OutcomeReasonDrained, wantErr: errDrained,
		},
		{
			name: "cancelled", end: func(cancel context.CancelFunc, _ chan struct{}) { cancel() },
			wantOutcome: service.OutcomeCancelled, wantErr: context.Canceled,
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
				initializer := func(service.FeatureDir, service.ActivityReporter, *godog.ScenarioContext) { bound.Add(1) }
				plan, recorded := newRecordingPlan(filepath.Join(dir, "smoke"), "")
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

// passingSteps binds the step "a", which passes.
func passingSteps(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Step(`^a$`, func() {})
}

// TestRunReturnsAfterItsSubscribers: Run returns only once a subscriber that takes a second over
// each event has read the run's end, on a bus that is closed by then.
func TestRunReturnsAfterItsSubscribers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		dir := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given a\n"})
		bus, events := recordingBus()
		var slow []service.Event
		attachTo(bus, func(e service.Event) {
			time.Sleep(time.Second)
			slow = append(slow, e)
		})

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, passingSteps), 2).
			Run(t.Context(), service.RunPlan{Path: filepath.Join(dir, "smoke"), Events: bus})

		// Assert
		require.NoError(t, err)
		require.Len(t, resultsOf(events()), 2)
		require.NotEmpty(t, slow)
		assert.IsType(t, service.RunFinishedEvent{}, slow[len(slow)-1])
		assert.Len(t, slow, len(events()), "the slow subscriber read every event")
		assert.Empty(t, bus.Publish(service.RunDrainingEvent{}), "the run closed the bus it published on")
	})
}

// TestRunRefusedLeavesNoSubscriber refuses a run in a bubble, which fails when a goroutine is
// still blocked at its end: a refused run attached nothing to a bus, its own or the plan's, and
// left no folder of its own.
func TestRunRefusedLeavesNoSubscriber(t *testing.T) {
	notEmpty := map[string]string{"smoke/a.feature": minimal, "out/old.txt": "another run's"}
	noBus := func() (*event.Bus[service.Event], func(*testing.T)) { return nil, func(*testing.T) {} }
	openBus := func() (*event.Bus[service.Event], func(*testing.T)) {
		bus, events := recordingBus()
		return bus, func(t *testing.T) {
			probe := service.RunDrainingEvent{}
			id := bus.Publish(probe)
			bus.Close()
			bus.Wait()
			assert.NotEmpty(t, id, "the bus is still open")
			assert.Equal(t, []service.Event{probe}, events(), "the run published nothing")
		}
	}
	accepting := func(appPondPool pond.Pool) func(func()) error { return appPondPool.Go }
	tests := []struct {
		name        string
		files       map[string]string
		concurrency int
		// bus makes the plan's bus and what is asserted of it once the run was refused.
		bus     func() (*event.Bus[service.Event], func(*testing.T))
		submit  func(appPondPool pond.Pool) func(func()) error
		wantErr error
		wantMsg string
	}{
		{name: "report directory not empty", files: notEmpty, concurrency: 2, bus: noBus, submit: accepting,
			wantErr: fs.ErrExist, wantMsg: "execution: report: "},
		{name: "concurrency above the root", files: notEmpty, concurrency: testRoot + 1, bus: noBus, submit: accepting,
			wantErr: config.ErrInvalid, wantMsg: "concurrency 17"},
		{name: "a path that does not exist", files: map[string]string{"other/a.feature": minimal}, concurrency: 2, bus: noBus, submit: accepting,
			wantErr: fs.ErrNotExist, wantMsg: "execution: "},
		{name: "the plan's bus is left open for its owner", files: notEmpty, concurrency: 2, bus: openBus, submit: accepting,
			wantErr: fs.ErrExist, wantMsg: "execution: report: "},
		{
			name: "a refused report subscriber leaves the plan's bus open", files: map[string]string{"smoke/a.feature": minimal}, concurrency: 2, bus: openBus,
			submit:  func(appPondPool pond.Pool) func(func()) error { return refusingAfter(0, appPondPool.Go) },
			wantErr: pond.ErrPoolStopped, wantMsg: "execution: subscribe: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, tt.files)
				exec := &MockBasedSuiteRunner{}
				bus, assertBus := tt.bus()
				plan := service.RunPlan{Path: filepath.Join(dir, "smoke"), ReportDirectory: filepath.Join(dir, "out"), Events: bus}
				r, ok := newRunner(exec, tt.concurrency).(*planRunner)
				require.True(t, ok)
				submit, running := tracking(tt.submit(newAppPondPool()))
				r.submit = submit

				// Act
				err := r.Run(t.Context(), plan)
				synctest.Wait()

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				require.ErrorContains(t, err, tt.wantMsg)
				exec.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
				assert.Zero(t, running(), "no subscriber of the run is left on the plan's bus")
				assertBus(t)
				left, globErr := filepath.Glob(filepath.Join(tmp, "sauron-*"))
				require.NoError(t, globErr)
				assert.Empty(t, left, "the run's folder is gone")
			})
		})
	}
}

func TestPlannedOf(t *testing.T) {
	// Arrange
	deploy := godogFeature(t, "deploy.feature", reportDeployFeature)
	smoke := godogFeature(t, "smoke.feature", reportSmokeFeature)
	type planned struct {
		name, group string
		steps       int
		keywords    []string
	}

	// Act
	_, got := plannedOf([]service.FeatureFile{deploy, smoke})

	// Assert
	described := make([]planned, 0, len(got))
	for _, p := range got {
		described = append(described, planned{name: p.Pickle.Name, group: p.Group, steps: len(p.Pickle.Steps), keywords: p.Keywords})
	}
	assert.Equal(t, []planned{
		{name: "Deploys on tag", group: "db", steps: 6, keywords: []string{"Given", "*", "And", "When", "Then", "But"}},
		{name: "Answers on /health", steps: 2, keywords: []string{"Given", "Then"}},
		{name: "Has no steps", keywords: []string{}},
	}, described, "every scenario, by feature file, in the order written, with its group and its steps' keywords")
}
