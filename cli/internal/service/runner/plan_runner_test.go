package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
	"github.com/raitonbl/sauron/cli/internal/service/runner/report"
)

const (
	minimal = "Feature: x\n  Scenario: y\n    Given a\n"
	broken  = "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"
)

// testRoot is the size of the scenarios pool of the tests' services: above any run's concurrency.
const testRoot = 16

// newRunner is the plan runner on runner, with a limit of n scenarios at once.
func newRunner(runner suiteRunner, n int) service.Runner {
	discovery, parser := realDiscovery()
	return newRunnerOf(parser, discovery, runner, noPlugins(), n)
}

// noPlugins is a plugin service with no plugin started.
func noPlugins() *servicemock.MockBasedPluginService {
	plugins := &servicemock.MockBasedPluginService{}
	plugins.On("List").Return([]service.Plugin(nil))
	return plugins
}

func newRunnerOf(parser service.FeatureParser, discovery service.DiscoveryService, runner suiteRunner, plugins service.PluginService, n int) service.Runner {
	cfg := config.Configuration{Concurrency: n, Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
	appPondPool := newAppPondPool()
	return &planRunner{
		parser: parser, discovery: discovery, runner: runner, plugins: plugins, cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: acceptingFiles(),
		scenarioPondPool: appPondPool.NewSubpool(testRoot), suitePondPool: appPondPool.NewSubpool(0), submit: appPondPool.Go,
	}
}

// wantSuite is what a suite runs: by feature file, under the test's folder, its
// scenarios' names, at what concurrency and with which tag filter.
type wantSuite struct {
	scenarios   map[string][]string
	tags        string
	concurrency int
}

// suiteFor matches the suite want describes, of the run's folder and the timeout.
func suiteFor(dir string, want wantSuite) any {
	return mock.MatchedBy(func(s suite) bool {
		scenarios := map[string][]string{}
		for _, f := range s.Features {
			path, _ := filepath.Rel(dir, f.Source.Path)
			for _, p := range f.Pickles {
				scenarios[filepath.ToSlash(path)] = append(scenarios[filepath.ToSlash(path)], p.Name)
			}
		}
		return s.Root != "" && s.Timeout == 30*time.Minute &&
			s.Tags == want.tags && s.Concurrency == want.concurrency &&
			reflect.DeepEqual(scenarios, want.scenarios)
	})
}

// finishEach publishes, as the suite, that each of its scenarios finished with outcome.
func finishEach(outcome service.Outcome) func(mock.Arguments) {
	return func(args mock.Arguments) {
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				s.Publish(service.ScenarioFinishedEvent{Result: service.ScenarioResult{Scenario: service.Pickle{Source: f.Source, Pickle: p}, Outcome: outcome}})
			}
		}
	}
}

func taggedSuite(tags string) any {
	return mock.MatchedBy(func(s suite) bool { return s.Tags == tags })
}

// assertOverviewHolds checks the overview.yaml of the report in reportDir holds each of want.
func assertOverviewHolds(t *testing.T, reportDir string, want []string) {
	t.Helper()
	for _, w := range want {
		assert.Contains(t, readFile(t, filepath.Join(reportDir, "overview.yaml")), w)
	}
}

func TestPlanRunnerRun(t *testing.T) {
	files := map[string]string{
		"collections/smoke/b.feature":        minimal,
		"collections/smoke/a.feature":        minimal,
		"collections/smoke/team-a/c.feature": minimal,
		"single/deploy.feature":              minimal,
		"collections/broken/a.feature":       minimal,
		"collections/broken/b.feature":       broken,
		"single/two.feature":                 "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
		"groups/a.feature":                   "Feature: x\n  @sauron_group_g\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
		"groups/b.feature":                   "@sauron_group_g\nFeature: x\n  Scenario: three\n    Given c\n",
		"groups/c.feature":                   "@sauron_group_h\nFeature: x\n  Scenario: four\n    Given d\n",
	}
	tests := []struct {
		name         string
		plan         service.RunPlan
		setup        func(exec *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string)
		wantFeatures []wantFeature
		// wantOverview are lines of the report's overview.yaml.
		wantOverview []string
		wantErr      error
		wantMsg      string
	}{
		{
			name: "runs the feature files of a collection as one suite, with a report",
			plan: newTestPlan("collections/smoke", "out"),
			setup: func(exec *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]service.Plugin(nil)).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"collections/smoke/a.feature": {"y"}, "collections/smoke/b.feature": {"y"}},
					concurrency: 4,
				})).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: service.Source{Path: "collections/smoke/a.feature", Collection: "smoke"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}},
				{source: service.Source{Path: "collections/smoke/b.feature", Collection: "smoke"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}},
			},
		},
		{
			name: "the report names the plugins started when the run starts",
			plan: newTestPlan("single/deploy.feature", "out"),
			setup: func(exec *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]service.Plugin{{Alias: "npm", Name: "npm-plugin", Version: "1.0.0", File: "./plugins/npm"}}).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"single/deploy.feature": {"y"}},
					concurrency: 4,
				})).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{{source: service.Source{Path: "single/deploy.feature"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}}},
			wantOverview: []string{"plugin:\n  - {alias: npm, name: npm-plugin, version: 1.0.0, file: ./plugins/npm}\n"},
		},
		{
			name: "a feature file given directly, without a report",
			plan: newTestPlan("single/deploy.feature", ""),
			setup: func(exec *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]service.Plugin(nil)).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"single/deploy.feature": {"y"}},
					concurrency: 4,
				})).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{{source: service.Source{Path: "single/deploy.feature"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}}},
		},
		{
			name: "each group is a suite of its own, at concurrency 1, beside the ungrouped suite at the run's; results by file in the order written",
			plan: newTestPlan("groups", ""),
			setup: func(exec *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]service.Plugin(nil)).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"groups/a.feature": {"two"}},
					tags:        "~@sauron_group_g&&~@sauron_group_h",
					concurrency: 4,
				})).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"groups/a.feature": {"one"}, "groups/b.feature": {"three"}},
					tags:        "@sauron_group_g",
					concurrency: 1,
				})).Run(finishEach(service.OutcomeFailed)).Return(nil).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"groups/c.feature": {"four"}},
					tags:        "@sauron_group_h",
					concurrency: 1,
				})).Run(finishEach(service.OutcomeSkipped)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: service.Source{Path: "groups/a.feature", Collection: "groups"}, scenarios: []string{"one", "two"}, outcomes: []service.Outcome{service.OutcomeFailed, service.OutcomePassed}},
				{source: service.Source{Path: "groups/b.feature", Collection: "groups"}, scenarios: []string{"three"}, outcomes: []service.Outcome{service.OutcomeFailed}},
				{source: service.Source{Path: "groups/c.feature", Collection: "groups"}, scenarios: []string{"four"}, outcomes: []service.Outcome{service.OutcomeSkipped}},
			},
		},
		{
			name:    "a missing path runs nothing",
			plan:    newTestPlan("absent", ""),
			wantErr: fs.ErrNotExist,
		},
		{
			name:    "a broken feature file runs nothing",
			plan:    newTestPlan("collections/broken", ""),
			wantMsg: "execution: parser: collections/broken/b.feature",
		},
		{
			name: "a suite runner error fails the run",
			plan: newTestPlan("single/deploy.feature", ""),
			setup: func(exec *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, _ string) {
				plugins.On("List").Return([]service.Plugin(nil)).Once()
				exec.On("Run", mock.Anything, mock.Anything).Return(errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			exec := &MockBasedSuiteRunner{}
			plugins := &servicemock.MockBasedPluginService{}
			discovery, parser := realDiscovery()
			svc := newRunnerOf(parser, discovery, exec, plugins, 4)
			if tt.setup != nil {
				tt.setup(exec, plugins, dir)
			}
			reportDir := tt.plan.ReportDirectory
			if reportDir != "" {
				reportDir = filepath.Join(dir, reportDir)
			}
			plan, recorded := newRecordingPlan(filepath.Join(dir, tt.plan.Path), reportDir)

			// Act
			err := svc.Run(t.Context(), plan)

			// Assert
			exec.AssertExpectations(t)
			plugins.AssertExpectations(t)
			if tt.wantErr != nil || tt.wantMsg != "" {
				require.Error(t, err)
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
				}
				assert.Contains(t, strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), ""), tt.wantMsg)
				return
			}
			require.NoError(t, err)
			_, results := recorded()
			assert.Equal(t, tt.wantFeatures, featuresOf(dir, results))
			assertOverviewHolds(t, plan.ReportDirectory, tt.wantOverview)
		})
	}
}

func TestPlanRunnerRunDir(t *testing.T) {
	t.Run("a run folder that cannot be made runs nothing", func(t *testing.T) {
		// Arrange
		dir := writeFiles(t, map[string]string{"a.feature": minimal})
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
		exec := &MockBasedSuiteRunner{}

		// Act
		err := newRunner(exec, 1).Run(t.Context(), newTestPlan(filepath.Join(dir, "a.feature"), ""))

		// Assert
		require.ErrorContains(t, err, "execution: run dir")
		exec.AssertExpectations(t)
	})

	t.Run("a run folder that cannot be removed fails the run", func(t *testing.T) {
		// Arrange
		requireLockable(t)
		dir := writeFiles(t, map[string]string{"a.feature": minimal})
		t.Setenv("TMPDIR", t.TempDir())
		var locked string
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		exec := &MockBasedSuiteRunner{}
		exec.On("Run", mock.Anything, mock.Anything).
			Run(func(args mock.Arguments) { locked, _ = lock(args.Get(1).(suite).Root) }).
			Return(nil).Once()

		// Act
		err := newRunner(exec, 1).Run(t.Context(), newTestPlan(filepath.Join(dir, "a.feature"), ""))

		// Assert
		require.ErrorContains(t, err, "execution: remove run dir")
		exec.AssertExpectations(t)
	})
}

// TestPlanRunnerRunTwice runs two Runs on one service at once, at a limit of 1, each a
// group whose suite runs until both do: a suite takes no slot, only its scenarios do, so the
// two overlap. Run with -race, it also guards that the runs share no state but the root.
func TestPlanRunnerRunTwice(t *testing.T) {
	// Arrange
	group := "@sauron_group_g\n" + minimal
	dir := writeFiles(t, map[string]string{"a.feature": group, "b.feature": group})
	var (
		mu      sync.Mutex
		roots   []string
		running sync.WaitGroup
	)
	running.Add(2)
	both := make(chan struct{})
	go func() { running.Wait(); close(both) }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	exec := &MockBasedSuiteRunner{}
	exec.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		s := args.Get(1).(suite)
		mu.Lock()
		roots = append(roots, s.Root)
		mu.Unlock()
		assert.DirExists(t, s.Root)
		running.Done()
		select {
		case <-both:
		case <-ctx.Done():
			t.Error("the runs' suites did not run at the same time")
		}
		finishEach(service.OutcomePassed)(args)
	}).Return(nil).Twice()
	svc := newRunner(exec, 1)
	paths := []string{"a.feature", "b.feature"}
	recorded := make([]func() ([]service.Scenario, []service.ScenarioResult), len(paths))
	errs := make([]error, len(paths))
	var runs sync.WaitGroup

	// Act
	for i, path := range paths {
		var plan service.RunPlan
		plan, recorded[i] = newRecordingPlan(filepath.Join(dir, path), "")
		runs.Go(func() {
			errs[i] = svc.Run(t.Context(), plan)
		})
	}
	runs.Wait()

	// Assert
	for i, path := range paths {
		require.NoError(t, errs[i])
		_, results := recorded[i]()
		assert.Equal(t, []wantFeature{{source: service.Source{Path: path}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}}}, featuresOf(dir, results))
	}
	require.Len(t, roots, 2)
	assert.NotEqual(t, roots[0], roots[1])
	for _, root := range roots {
		assert.NoDirExists(t, root)
	}
	exec.AssertExpectations(t)
}

// TestPlanRunnerRunsSuitesAtOnce runs, in a bubble, the ungrouped suite and the group
// "g", each taking 10s: whatever the limit, both start with the run, since only a scenario
// waits for a slot.
func TestPlanRunnerRunsSuitesAtOnce(t *testing.T) {
	for _, limit := range []int{1, 2} {
		t.Run(fmt.Sprintf("at a limit of %d", limit), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, map[string]string{
					"smoke/u.feature": minimal,
					"smoke/g.feature": "@sauron_group_g\n" + minimal,
				})
				start := time.Now()
				var (
					mu       sync.Mutex
					calledAt = map[string]time.Duration{}
				)
				exec := &MockBasedSuiteRunner{}
				exec.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					mu.Lock()
					calledAt[args.Get(1).(suite).Tags] = time.Since(start)
					mu.Unlock()
					time.Sleep(10 * time.Second)
				}).Return(nil).Twice()

				plan, recorded := newRecordingPlan(filepath.Join(dir, "smoke"), "")

				// Act
				err := newRunner(exec, limit).Run(t.Context(), plan)

				// Assert
				require.NoError(t, err)
				planned, _ := recorded()
				require.Len(t, planned, 2)
				exec.AssertExpectations(t)
				assert.Equal(t, map[string]time.Duration{"@sauron_group_g": 0, "~@sauron_group_g": 0}, calledAt)
			})
		})
	}
}

// TestPlanRunnerOnAScenariosPoolOfOne runs, in a bubble, two groups and an ungrouped scenario with a report
// over a scenarios pool of one worker: the suites, the admission watcher and the bus's subscribers never take
// that worker, so every scenario runs and nothing is left blocked.
func TestPlanRunnerOnAScenariosPoolOfOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		two := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given a\n"
		dir := writeFiles(t, map[string]string{
			"smoke/g.feature": "@sauron_group_g\n" + two, "smoke/h.feature": "@sauron_group_h\n" + two, "smoke/u.feature": minimal,
		})
		initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Step(`^a$`, func() error { return nil })
		}
		cfg := config.Configuration{Concurrency: 1, Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
		discovery, parser := realDiscovery()
		appPondPool := newAppPondPool()
		svc := &planRunner{
			parser: parser, discovery: discovery, runner: newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer),
			plugins: noPlugins(), cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: acceptingFiles(),
			scenarioPondPool: appPondPool.NewSubpool(1), suitePondPool: appPondPool.NewSubpool(0), submit: appPondPool.Go,
		}

		plan, recorded := newRecordingPlan(filepath.Join(dir, "smoke"), filepath.Join(dir, "out"))

		// Act
		err := svc.Run(t.Context(), plan)
		synctest.Wait()

		// Assert
		require.NoError(t, err)
		_, results := recorded()
		require.Len(t, results, 5)
		for _, result := range results {
			assert.Equal(t, service.OutcomePassed, result.Outcome, result.Scenario.Name)
		}
	})
}

// TestPlanRunnerRunsGodogInParallel runs the ungrouped suite and a group at once, on
// the real executor: run with -race, it guards that godog shares no state between them.
// Each scenario's folder is in its own feature file's folder, in the run's folder.
func TestPlanRunnerRunsGodogInParallel(t *testing.T) {
	// Arrange
	feature := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	collections := writeFiles(t, map[string]string{"smoke/a.feature": feature, "smoke/b.feature": feature, "smoke/c.feature": "@sauron_group_g\n" + feature})
	var (
		mu   sync.Mutex
		dirs = map[string]map[string]bool{}
	)
	initializer := func(dir service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			got, err := dir(p.Uri)
			if !assert.NoError(t, err) { // not require: a hook runs on godog's goroutines, where FailNow must not
				return ctx, err
			}
			mu.Lock()
			defer mu.Unlock()
			assert.DirExists(t, got)
			if dirs[p.Uri] == nil {
				dirs[p.Uri] = map[string]bool{}
			}
			dirs[p.Uri][got] = true
			return ctx, nil
		})
	}

	plan, recorded := newRecordingPlan(filepath.Join(collections, "smoke"), filepath.Join(collections, "out"))

	// Act
	err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 3).Run(t.Context(), plan)

	// Assert
	require.NoError(t, err)
	_, results := recorded()
	features := byFeature(results)
	require.Len(t, features, 3)
	require.Len(t, dirs, 3)
	for path, folders := range dirs {
		require.Len(t, folders, 1, "the scenarios of %s share its folder", path)
		for dir := range folders {
			assert.True(t, strings.HasPrefix(filepath.Base(dir), report.FeatureName(path)+"-"), "%s is named after %s", dir, path)
			assert.True(t, strings.HasPrefix(filepath.Base(filepath.Dir(dir)), "sauron-"), "%s is in the run's folder", dir)
			assert.NoDirExists(t, filepath.Dir(dir), "the run's folder is removed after it")
		}
	}
	for _, f := range features {
		names := make([]string, 0, len(f))
		for _, s := range f {
			assert.ErrorIs(t, s.Err, errNotImplemented)
			names = append(names, s.Scenario.Name)
		}
		assert.Equal(t, []string{"one", "two", "three"}, names, "the scenarios of %s, in the order written", f[0].Scenario.Source.Path)
	}
}

// planRunnerIn is what the graph gives newPlanRunner.
type planRunnerIn = struct {
	fx.In
	Parser           service.FeatureParser
	Discovery        service.DiscoveryService
	Plugins          service.PluginService
	Logger           *zap.Logger
	Tracer           trace.Tracer
	Initializer      service.ScenarioInitializer
	Build            config.BuildInfo
	Cfg              config.Configuration
	Mask             *config.SecretMask
	Router           *telemetry.TraceFileRouter
	ScenarioPondPool pond.Pool `name:"scenarioPondPool"`
	SuitePondPool    pond.Pool `name:"suitePondPool"`
	AppPondPool      pond.Pool `name:"appPondPool"`
}

// TestPlanRunnerRunTraces builds the service as the graph does: a scenario's trace is
// recorded on the tracer the service was given, and ScenarioStartedEvent carries its id.
func TestPlanRunnerRunTraces(t *testing.T) {
	// Arrange
	collections := writeFiles(t, map[string]string{"smoke/a.feature": minimal})
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^a$`, func() error { return nil })
	}
	cfg := config.Configuration{Concurrency: 1, Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
	bus, events := recordingBus()
	discovery, parser := realDiscovery()
	appPondPool := newAppPondPool()

	// Act
	err := newPlanRunner(planRunnerIn{
		Parser: parser, Discovery: discovery, Plugins: noPlugins(), Logger: zap.NewNop(), Tracer: tracer, Initializer: initializer,
		Cfg: cfg, Mask: config.NewSecretMask(cfg), ScenarioPondPool: appPondPool.NewSubpool(1), SuitePondPool: appPondPool.NewSubpool(0), AppPondPool: appPondPool,
	}).Run(t.Context(), service.RunPlan{Path: filepath.Join(collections, "smoke"), Events: bus})

	// Assert
	require.NoError(t, err)
	var recorded []string
	for _, span := range recorder.Ended() {
		if span.Name() == "scenario y" {
			recorded = append(recorded, span.SpanContext().TraceID().String())
		}
	}
	require.Len(t, recorded, 1)
	assert.Equal(t, recorded, traceIDsOf(events()))
}

// probe is an initializer for the tests run in a bubble: each scenario, once it starts,
// calls during with its feature file's name and its own, then sleeps for as long as
// sleep says, the later in the file the shorter by default, so with room the later ones
// finish first.
type probe struct {
	mu     sync.Mutex
	during func(file, scenario string, start bool)
	sleep  func(file, scenario string, line int64) time.Duration
}

func (p *probe) initialize(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Before(func(ctx context.Context, s *godog.Scenario) (context.Context, error) {
		file := report.FeatureName(s.Uri)
		p.mu.Lock()
		p.during(file, s.Name, true)
		p.mu.Unlock()
		sleep := time.Duration(10-s.Location.Line) * time.Second
		if p.sleep != nil {
			sleep = p.sleep(file, s.Name, s.Location.Line)
		}
		time.Sleep(sleep)
		p.mu.Lock()
		p.during(file, s.Name, false)
		p.mu.Unlock()
		return ctx, nil
	})
}

// namesOf is the names of results, by feature file.
func namesOf(results []service.ScenarioResult) [][]string {
	features := byFeature(results)
	names := make([][]string, 0, len(features))
	for _, f := range features {
		var feature []string
		for _, s := range f {
			feature = append(feature, s.Scenario.Name)
		}
		names = append(names, feature)
	}
	return names
}

// TestPlanRunnerRunsScenariosInSlots runs in a bubble and counts the scenarios
// running at once. Its per-run pool is not stopped: pond stops a pool through its default
// pool, which is outside the bubble; its idle workers exit on their own.
func TestPlanRunnerRunsScenariosInSlots(t *testing.T) {
	three := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	tests := []struct {
		name      string
		limit     int
		files     map[string]string
		wantPeak  int
		wantNames [][]string
	}{
		{
			name:      "ungrouped scenarios of one feature file overlap, up to the limit",
			limit:     2,
			files:     map[string]string{"smoke/a.feature": three},
			wantPeak:  2,
			wantNames: [][]string{{"one", "two", "three"}},
		},
		{
			name:      "at a limit of 1, one scenario at a time",
			limit:     1,
			files:     map[string]string{"smoke/a.feature": three},
			wantPeak:  1,
			wantNames: [][]string{{"one", "two", "three"}},
		},
		{
			name:      "a group runs one scenario at a time",
			limit:     2,
			files:     map[string]string{"smoke/a.feature": "@sauron_group_g\n" + three},
			wantPeak:  1,
			wantNames: [][]string{{"one", "two", "three"}},
		},
		{
			name:      "a group runs beside the ungrouped scenarios",
			limit:     4,
			files:     map[string]string{"smoke/a.feature": "@sauron_group_g\n" + three, "smoke/b.feature": three},
			wantPeak:  4,
			wantNames: [][]string{{"one", "two", "three"}, {"one", "two", "three"}},
		},
		{
			name:  "never more than the limit across the ungrouped suite and the groups",
			limit: 3,
			files: map[string]string{
				"smoke/a.feature": "@sauron_group_g\n" + three, "smoke/b.feature": "@sauron_group_h\n" + three,
				"smoke/c.feature": three, "smoke/d.feature": three,
			},
			wantPeak:  3,
			wantNames: [][]string{{"one", "two", "three"}, {"one", "two", "three"}, {"one", "two", "three"}, {"one", "two", "three"}},
		},
		{
			name:  "more groups than slots: never more than the limit",
			limit: 2,
			files: map[string]string{
				"smoke/a.feature": "@sauron_group_g\n" + three, "smoke/b.feature": "@sauron_group_h\n" + three,
				"smoke/c.feature": "@sauron_group_i\n" + three, "smoke/d.feature": three,
			},
			wantPeak:  2,
			wantNames: [][]string{{"one", "two", "three"}, {"one", "two", "three"}, {"one", "two", "three"}, {"one", "two", "three"}},
		},
		{
			name:  "at a limit of 1, the ungrouped suite and two groups run one scenario at a time",
			limit: 1,
			files: map[string]string{
				"smoke/a.feature": "@sauron_group_g\n" + three, "smoke/b.feature": "@sauron_group_h\n" + three, "smoke/c.feature": three,
			},
			wantPeak:  1,
			wantNames: [][]string{{"one", "two", "three"}, {"one", "two", "three"}, {"one", "two", "three"}},
		},
		{
			name:      "results keep the order written, though later scenarios finish first",
			limit:     6,
			files:     map[string]string{"smoke/a.feature": three, "smoke/b.feature": three},
			wantPeak:  6,
			wantNames: [][]string{{"one", "two", "three"}, {"one", "two", "three"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				collections := writeFiles(t, tt.files)
				var running, peak int
				p := &probe{during: func(_, _ string, start bool) {
					if start {
						running++
						peak = max(peak, running)
						return
					}
					running--
				}}

				plan, recorded := newRecordingPlan(filepath.Join(collections, "smoke"), "")

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, p.initialize), tt.limit).Run(t.Context(), plan)

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantPeak, peak)
				_, results := recorded()
				assert.Equal(t, tt.wantNames, namesOf(results))
			})
		})
	}
}

// TestPlanRunnerRunsAGroupInOrder runs a group spread over two feature files, the
// earlier scenarios the longer: they still run one at a time, in the order written.
func TestPlanRunnerRunsAGroupInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		collections := writeFiles(t, map[string]string{
			"smoke/a.feature": "@sauron_group_g\nFeature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
			"smoke/b.feature": "Feature: x\n  @sauron_group_g\n  Scenario: three\n    Given c\n  Scenario: free\n    Given d\n",
		})
		var events []string
		p := &probe{during: func(file, scenario string, start bool) {
			if file == "a" || scenario == "three" {
				events = append(events, fmt.Sprintf("%s:%s %t", file, scenario, start))
			}
		}}

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, p.initialize), 4).Run(t.Context(), newTestPlan(filepath.Join(collections, "smoke"), ""))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"a:one true", "a:one false", "a:two true", "a:two false", "b:three true", "b:three false"}, events)
	})
}

// groupWatch counts, for TestPlanRunnerGroupSlotIsGivenBack, the ungrouped scenarios
// running at once while the group "g" runs and after it ended.
type groupWatch struct {
	group, ended                  bool
	ungrouped, during, afterGroup int
}

func (w *groupWatch) see(file, _ string, start bool) {
	switch {
	case file == "g":
		w.group, w.ended = start, !start
	case !start:
		w.ungrouped--
	default:
		w.ungrouped++
		if w.group {
			w.during = max(w.during, w.ungrouped)
		}
		if w.ended {
			w.afterGroup = max(w.afterGroup, w.ungrouped)
		}
	}
}

// TestPlanRunnerGroupSlotIsGivenBack runs, in a bubble at a limit of 2, a group whose
// one scenario takes 25s beside six ungrouped scenarios of 10s each: the ungrouped scenarios
// run one at a time while the group holds a slot, and two at a time once it gave it back.
func TestPlanRunnerGroupSlotIsGivenBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		six := "Feature: x\n  Scenario: u1\n    Given a\n  Scenario: u2\n    Given a\n  Scenario: u3\n    Given a\n" +
			"  Scenario: u4\n    Given a\n  Scenario: u5\n    Given a\n  Scenario: u6\n    Given a\n"
		collections := writeFiles(t, map[string]string{"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: long\n    Given a\n", "smoke/u.feature": six})
		w := &groupWatch{}
		p := &probe{during: w.see, sleep: func(file, _ string, _ int64) time.Duration {
			if file == "g" {
				return 25 * time.Second
			}
			return 10 * time.Second
		}}

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, p.initialize), 2).Run(t.Context(), newTestPlan(filepath.Join(collections, "smoke"), ""))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 1, w.during, "one ungrouped scenario at a time while the group runs")
		assert.Equal(t, 2, w.afterGroup, "two once the group ended")
	})
}

// TestPlanRunnerWaitingScenarioStartsWithItsWholeTimeout runs, in a bubble at a limit
// of 1, the groups g and h, each a scenario of 20m: the one that waits for the slot waits outside
// its 30m timeout and outside its duration.
func TestPlanRunnerWaitingScenarioStartsWithItsWholeTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		collections := writeFiles(t, map[string]string{
			"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: g\n    Given takes 20m\n",
			"smoke/h.feature": "@sauron_group_h\nFeature: x\n  Scenario: h\n    Given takes 20m\n",
		})
		var (
			mu   sync.Mutex
			left []time.Duration
		)
		initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Step(`^takes (\d+)m$`, func(ctx context.Context, minutes int) error {
				if deadline, ok := ctx.Deadline(); ok {
					mu.Lock()
					left = append(left, time.Until(deadline))
					mu.Unlock()
				}
				time.Sleep(time.Duration(minutes) * time.Minute)
				return nil
			})
		}
		bus, events := recordingBus()
		start := time.Now()

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 1).
			Run(t.Context(), service.RunPlan{Path: filepath.Join(collections, "smoke"), Events: bus})

		// Assert
		require.NoError(t, err)
		var startedAt []time.Duration
		for _, e := range events() {
			if e, ok := e.(service.ScenarioStartedEvent); ok {
				startedAt = append(startedAt, e.At.Sub(start))
			}
		}
		assert.Equal(t, []time.Duration{0, 20 * time.Minute}, startedAt)
		assert.Equal(t, []time.Duration{30 * time.Minute, 30 * time.Minute}, left, "the whole timeout is left once it starts")
		results := resultsOf(events())
		require.Len(t, results, 2)
		for _, result := range results {
			assert.Equal(t, service.OutcomePassed, result.Outcome)
			assert.Equal(t, 20*time.Minute, result.Duration, "its own run, not the wait")
		}
	})
}

func TestPlanRunnerRunFailsOnlyTheFeatureOfAFailingScenario(t *testing.T) {
	// Arrange
	collections := writeFiles(t, map[string]string{
		"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given ok\n  Scenario: two\n    Given fail\n",
		"smoke/b.feature": "Feature: x\n  Scenario: three\n    Given ok\n",
	})
	initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^ok$`, func() error { return nil })
		sc.Step(`^fail$`, func() error { return errBoom })
	}

	plan, recorded := newRecordingPlan(filepath.Join(collections, "smoke"), "")

	// Act
	err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 2).Run(t.Context(), plan)

	// Assert
	require.NoError(t, err)
	_, results := recorded()
	assert.Equal(t, [][]service.Outcome{{service.OutcomePassed, service.OutcomeFailed}, {service.OutcomePassed}}, outcomesByFeature(results))
	assert.True(t, slices.ContainsFunc(results, func(r service.ScenarioResult) bool { return r.Outcome != service.OutcomePassed }))
}

// TestPlanRunnerRunCancelled cancels the run during the first scenario, with room
// for one at a time: the running scenario is cancelled, and the scenarios still queued are
// cancelled without a hook run.
func TestPlanRunnerRunCancelled(t *testing.T) {
	// Arrange
	collections := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hooks := &servicemock.MockBasedScenarioInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	allow(hooks)

	plan, recorded := newRecordingPlan(filepath.Join(collections, "smoke"), "")

	// Act
	err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize), 1).Run(ctx, plan)

	// Assert
	require.NoError(t, err)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "three")
	_, results := recorded()
	require.Len(t, byFeature(results), 1)
	outcomes := make([]service.Outcome, 0, 3)
	for _, s := range results {
		outcomes = append(outcomes, s.Outcome)
	}
	assert.Equal(t, []service.Outcome{service.OutcomeCancelled, service.OutcomeCancelled, service.OutcomeCancelled}, outcomes)
}

// TestPlanRunnerRunCancelledWhileWaiting runs two suites with room for one: the scenario
// that takes the slot first cancels the run, and the other, waiting for the slot, is cancelled
// without running a hook.
func TestPlanRunnerRunCancelledWhileWaiting(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
	}{
		{
			name:  "two groups",
			files: map[string]string{"smoke/a.feature": "@sauron_group_g\n" + minimal, "smoke/b.feature": "@sauron_group_h\n" + minimal},
		},
		{
			name:  "a group and an ungrouped scenario",
			files: map[string]string{"smoke/a.feature": "@sauron_group_g\n" + minimal, "smoke/b.feature": minimal},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				collections := writeFiles(t, tt.files)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				hooks := &servicemock.MockBasedScenarioInitializer{}
				hooks.On("BeforeScenario", mock.Anything, mock.Anything).Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
				allow(hooks)

				plan, recorded := newRecordingPlan(filepath.Join(collections, "smoke"), "")

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize), 1).Run(ctx, plan)

				// Assert
				require.NoError(t, err)
				hooks.AssertNumberOfCalls(t, "BeforeScenario", 1)
				_, results := recorded()
				outcomes := make([]service.Outcome, 0, 2)
				for _, s := range results {
					outcomes = append(outcomes, s.Outcome)
				}
				assert.ElementsMatch(t, []service.Outcome{service.OutcomeCancelled, service.OutcomeCancelled}, outcomes)
			})
		})
	}
}

// TestPlanRunnerRunGroupConflictMessage checks a group error, which the parser
// returns with the feature, fails the run with the parser's text, before anything runs,
// and only once every file is read.
func TestPlanRunnerRunGroupConflictMessage(t *testing.T) {
	a, b := service.Source{Path: "a.feature"}, service.Source{Path: "b.feature"}
	errConflict := errors.New("group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b")
	errSyntax := errors.New("parser: b.feature: (3:5): expected: #EOF")
	feature := func(src service.Source) service.FeatureFile {
		return service.FeatureFile{Source: src, Pickles: []*messages.Pickle{{Name: "y"}}}
	}
	tests := []struct {
		name    string
		setup   func(*servicemock.MockBasedFeatureParser)
		wantErr error
		wantMsg string
	}{
		{
			name: "a group error",
			setup: func(p *servicemock.MockBasedFeatureParser) {
				p.On("Parse", mock.Anything, a).Return(feature(a), errConflict).Once()
				p.On("Parse", mock.Anything, b).Return(feature(b), nil).Once()
			},
			wantErr: errConflict,
			wantMsg: "execution: group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name: "two group errors in a file report the first",
			setup: func(p *servicemock.MockBasedFeatureParser) {
				p.On("Parse", mock.Anything, a).Return(feature(a), errors.Join(errConflict, errors.New("group: scenario is in two groups: a.feature:7"))).Once()
				p.On("Parse", mock.Anything, b).Return(feature(b), nil).Once()
			},
			wantErr: errConflict,
			wantMsg: "execution: group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name: "a later file that cannot be read fails first",
			setup: func(p *servicemock.MockBasedFeatureParser) {
				p.On("Parse", mock.Anything, a).Return(feature(a), errConflict).Once()
				p.On("Parse", mock.Anything, b).Return(service.FeatureFile{}, errSyntax).Once()
			},
			wantErr: errSyntax,
			wantMsg: "execution: parser: b.feature: (3:5): expected: #EOF",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery, parser, exec := &servicemock.MockBasedDiscoveryService{}, &servicemock.MockBasedFeatureParser{}, &MockBasedSuiteRunner{}
			discovery.On("Discover", mock.Anything, "smoke").Return([]service.Source{a, b}, nil).Once()
			tt.setup(parser)

			// Act
			err := newRunnerOf(parser, discovery, exec, noPlugins(), 4).Run(t.Context(), newTestPlan("smoke", ""))

			// Assert
			discovery.AssertExpectations(t)
			parser.AssertExpectations(t)
			exec.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
			require.ErrorIs(t, err, tt.wantErr)
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

// TestPlanRunnerRunTellsAPartialRun runs an ungrouped suite and a group: a suite that fails
// still leaves what ran on the plan's bus, between the run's start and its end with the run's
// error, which Run returns.
func TestPlanRunnerRunTellsAPartialRun(t *testing.T) {
	files := map[string]string{
		"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n",
		"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: two\n    Given b\n",
	}
	tests := []struct {
		name         string
		setup        func(exec *MockBasedSuiteRunner)
		wantFeatures []wantFeature
		wantErr      error
		wantMsg      string
	}{
		{
			name: "a suite that fails after its scenarios ran",
			setup: func(exec *MockBasedSuiteRunner) {
				exec.On("Run", mock.Anything, taggedSuite("~@sauron_group_g")).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
				exec.On("Run", mock.Anything, taggedSuite("@sauron_group_g")).Run(finishEach(service.OutcomeFailed)).Return(errBoom).Once()
			},
			wantFeatures: []wantFeature{
				{source: service.Source{Path: "smoke/a.feature", Collection: "smoke"}, scenarios: []string{"one"}, outcomes: []service.Outcome{service.OutcomePassed}},
				{source: service.Source{Path: "smoke/g.feature", Collection: "smoke"}, scenarios: []string{"two"}, outcomes: []service.Outcome{service.OutcomeFailed}},
			},
			wantErr: errBoom,
			wantMsg: "execution: boom",
		},
		{
			name: "a suite that fails before any of its scenarios finished",
			setup: func(exec *MockBasedSuiteRunner) {
				exec.On("Run", mock.Anything, taggedSuite("~@sauron_group_g")).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
				exec.On("Run", mock.Anything, taggedSuite("@sauron_group_g")).Return(errBoom).Once()
			},
			wantFeatures: []wantFeature{
				{source: service.Source{Path: "smoke/a.feature", Collection: "smoke"}, scenarios: []string{"one"}, outcomes: []service.Outcome{service.OutcomePassed}},
			},
			wantErr: errBoom,
			wantMsg: "execution: boom",
		},
		{
			name: "every suite succeeds",
			setup: func(exec *MockBasedSuiteRunner) {
				exec.On("Run", mock.Anything, taggedSuite("~@sauron_group_g")).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
				exec.On("Run", mock.Anything, taggedSuite("@sauron_group_g")).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: service.Source{Path: "smoke/a.feature", Collection: "smoke"}, scenarios: []string{"one"}, outcomes: []service.Outcome{service.OutcomePassed}},
				{source: service.Source{Path: "smoke/g.feature", Collection: "smoke"}, scenarios: []string{"two"}, outcomes: []service.Outcome{service.OutcomePassed}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			exec := &MockBasedSuiteRunner{}
			tt.setup(exec)
			bus, events := recordingBus()

			// Act
			err := newRunner(exec, 2).Run(t.Context(), service.RunPlan{Path: filepath.Join(dir, "smoke"), Events: bus})

			// Assert
			exec.AssertExpectations(t)
			seen := events()
			assert.Equal(t, tt.wantFeatures, featuresOf(dir, resultsOf(seen)))
			require.NotEmpty(t, seen)
			started, ok := seen[0].(service.RunStartedEvent)
			require.True(t, ok, "the first event is RunStartedEvent")
			planned := make([]string, 0, len(started.Scenarios))
			for _, p := range started.Scenarios {
				planned = append(planned, p.Pickle.Name+" in group "+p.Group)
			}
			assert.Equal(t, []string{"one in group ", "two in group g"}, planned, "every scenario, by feature file, in the order written")
			finished, ok := seen[len(seen)-1].(service.RunFinishedEvent)
			require.True(t, ok, "the last event is RunFinishedEvent")
			if tt.wantErr == nil {
				require.NoError(t, err)
				assert.NoError(t, finished.Err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			assert.EqualError(t, err, tt.wantMsg)
			assert.ErrorIs(t, finished.Err, tt.wantErr)
		})
	}
}

// drainingSteps binds "drain", which lets the run's other goroutines reach what they wait for,
// closes drain the first time, then lets them see it before the step ends, and "still runs", a
// step after it.
func drainingSteps(drain chan struct{}) service.ScenarioInitializer {
	var once sync.Once
	return func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^drain$`, func() error {
			time.Sleep(time.Second)
			once.Do(func() { close(drain) })
			time.Sleep(time.Second)
			return nil
		})
		sc.Step(`^still runs$`, func() error { return nil })
	}
}

type outcomeOf struct {
	name    string
	outcome service.Outcome
	reason  service.OutcomeReason
}

func outcomesOf(results []service.ScenarioResult) []outcomeOf {
	var got []outcomeOf
	for _, s := range results {
		got = append(got, outcomeOf{name: s.Scenario.Name, outcome: s.Outcome, reason: s.Reason})
	}
	return got
}

func outcomesByFeature(results []service.ScenarioResult) [][]service.Outcome {
	var got [][]service.Outcome
	for _, f := range byFeature(results) {
		var outcomes []service.Outcome
		for _, s := range f {
			outcomes = append(outcomes, s.Outcome)
		}
		got = append(got, outcomes)
	}
	return got
}

var reasonNames = map[service.OutcomeReason]string{
	service.OutcomeReasonDrained: " DRAINED",
}

// scenarioEventsOf describes, in order, the scenario events of the feature file named file.
func scenarioEventsOf(events []service.Event, file string) []string {
	var got []string
	for _, e := range events {
		switch e := e.(type) {
		case service.ScenarioStartedEvent:
			if filepath.Base(e.Scenario.Source.Path) == file {
				got = append(got, "started "+e.Scenario.Name)
			}
		case service.ScenarioFinishedEvent:
			if filepath.Base(e.Result.Scenario.Source.Path) == file {
				got = append(got, fmt.Sprintf("finished %s %s%s", e.Result.Scenario.Name, e.Result.Outcome, reasonNames[e.Result.Reason]))
			}
		}
	}
	return got
}

func countDraining(events []service.Event) int {
	n := 0
	for _, e := range events {
		if _, ok := e.(service.RunDrainingEvent); ok {
			n++
		}
	}
	return n
}

// TestPlanRunnerDrain closes the drain from the first scenario's step, in a bubble, once
// every other scenario waits for its slot.
func TestPlanRunnerDrain(t *testing.T) {
	const (
		drained = "Feature: x\n  Scenario: y\n    Given drain\n"
		three   = "Feature: x\n  Scenario: one\n    Given drain\n    And still runs\n  Scenario: two\n    Given drain\n  Scenario: three\n    Given drain\n"
	)
	var (
		passed  = func(name string) outcomeOf { return outcomeOf{name: name, outcome: service.OutcomePassed} }
		skipped = func(name string) outcomeOf {
			return outcomeOf{name: name, outcome: service.OutcomeSkipped, reason: service.OutcomeReasonDrained}
		}
		// ranAndWaited are the scenario events of the two feature files, in either order: the
		// scenario that took the slot ran, the one that waited for it never started.
		ranAndWaited = [][]string{{"started y", "finished y PASSED"}, {"finished y SKIPPED DRAINED"}}
	)
	tests := []struct {
		name  string
		limit int
		files map[string]string
		want  []outcomeOf
		// wantEvents are the scenario events of each feature file, in any order of the files.
		wantEvents [][]string
	}{
		{
			name:  "the running scenario finishes its steps and passes; the ones not yet initialised are skipped",
			limit: 1,
			files: map[string]string{"smoke/a.feature": three},
			want:  []outcomeOf{passed("one"), skipped("two"), skipped("three")},
		},
		{
			name:  "a group admits no further scenario",
			limit: 1,
			files: map[string]string{"smoke/a.feature": "@sauron_group_g\n" + three},
			want:  []outcomeOf{passed("one"), skipped("two"), skipped("three")},
		},
		{
			name:       "a group's scenario waiting for the slot is skipped",
			limit:      1,
			files:      map[string]string{"smoke/a.feature": "@sauron_group_g\n" + drained, "smoke/b.feature": "@sauron_group_h\n" + drained},
			want:       []outcomeOf{passed("y"), skipped("y")},
			wantEvents: ranAndWaited,
		},
		{
			name:       "an ungrouped scenario waiting for the slot beside a group is skipped",
			limit:      1,
			files:      map[string]string{"smoke/a.feature": drained, "smoke/b.feature": "@sauron_group_h\n" + drained},
			want:       []outcomeOf{passed("y"), skipped("y")},
			wantEvents: ranAndWaited,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				collections := writeFiles(t, tt.files)
				drain := make(chan struct{})
				bus, events := recordingBus()

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, drainingSteps(drain)), tt.limit).
					Run(t.Context(), service.RunPlan{Path: filepath.Join(collections, "smoke"), Events: bus, Drain: drain})

				// Assert
				require.NoError(t, err)
				assert.ElementsMatch(t, tt.want, outcomesOf(resultsOf(events())))
				assert.Equal(t, 1, countDraining(events()), "RunDrainingEvent once")
				if tt.wantEvents != nil {
					byFile := make([][]string, 0, len(tt.files))
					for file := range tt.files {
						byFile = append(byFile, scenarioEventsOf(events(), filepath.Base(file)))
					}
					assert.ElementsMatch(t, tt.wantEvents, byFile)
				}
			})
		})
	}
}

// TestPlanRunnerDrainThenCancel drains the run, then cancels it a minute later: the
// running step, which would wait an hour, ends at the cancel, not at the drain, and its scenario
// is cancelled. A scenario
// that had not started at the drain stays Skipped with reason Drained after the cancel.
func TestPlanRunnerDrainThenCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		collections := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given drain and wait\n  Scenario: two\n    Given drain and wait\n"})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		drain := make(chan struct{})
		var interruptedAfter time.Duration
		initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Step(`^drain and wait$`, func(ctx context.Context) error {
				start := time.Now()
				close(drain)
				time.AfterFunc(time.Minute, cancel)
				select {
				case <-ctx.Done():
					interruptedAfter = time.Since(start)
					return ctx.Err()
				case <-time.After(time.Hour):
					return nil
				}
			})
		}
		bus, events := recordingBus()

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 1).
			Run(ctx, service.RunPlan{Path: filepath.Join(collections, "smoke"), Events: bus, Drain: drain})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, time.Minute, interruptedAfter, "the step ends at the cancel")
		results := resultsOf(events())
		require.Len(t, byFeature(results), 1)
		require.Len(t, results, 2)
		result := results[0]
		assert.Equal(t, service.OutcomeCancelled, result.Outcome)
		assert.ErrorIs(t, result.Err, context.Canceled)
		assert.Equal(t, []outcomeOf{
			{name: "one", outcome: service.OutcomeCancelled},
			{name: "two", outcome: service.OutcomeSkipped, reason: service.OutcomeReasonDrained},
		}, outcomesOf(results), "the scenario not started at the drain stays Drained after the cancel")
		assert.Equal(t, 1, countDraining(events()), "RunDrainingEvent once")
	})
}

// TestPlanRunnerNilDrain runs in a bubble, so the watcher of a drain that never
// comes must still exit with the run.
func TestPlanRunnerNilDrain(t *testing.T) {
	tests := []struct {
		name  string
		drain <-chan struct{}
	}{
		{name: "a nil drain never drains"},
		{name: "a drain never closed never drains", drain: make(chan struct{})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				collections := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given still runs\n  Scenario: two\n    Given still runs\n"})
				bus, events := recordingBus()

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, drainingSteps(make(chan struct{}))), 1).
					Run(t.Context(), service.RunPlan{Path: filepath.Join(collections, "smoke"), Events: bus, Drain: tt.drain})

				// Assert
				require.NoError(t, err)
				assert.Equal(t, []outcomeOf{
					{name: "one", outcome: service.OutcomePassed},
					{name: "two", outcome: service.OutcomePassed},
				}, outcomesOf(resultsOf(events())))
				assert.Zero(t, countDraining(events()))
			})
		})
	}
}

// TestRunSubscribersSeeOneOrder runs, in a bubble, 16 scenarios 8 at a time, each taking the
// same second, so that they finish at once: two subscribers of the run read the same events in
// the same order.
func TestRunSubscribersSeeOneOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var content strings.Builder
		content.WriteString("Feature: x\n")
		for i := range 16 {
			fmt.Fprintf(&content, "  Scenario: s%d\n    Given a\n", i)
		}
		dir := writeFiles(t, map[string]string{"smoke/a.feature": content.String()})
		initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Step(`^a$`, func() { time.Sleep(time.Second) })
		}
		bus, first := recordingBus()
		record, second := recordEvents()
		attachTo(bus, record)

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 8).
			Run(t.Context(), service.RunPlan{Path: filepath.Join(dir, "smoke"), Events: bus})

		// Assert
		require.NoError(t, err)
		events := first()
		require.Len(t, resultsOf(events), 16)
		require.NotEmpty(t, events)
		assert.Equal(t, events, second())
		assert.IsType(t, service.RunFinishedEvent{}, events[len(events)-1])
	})
}
