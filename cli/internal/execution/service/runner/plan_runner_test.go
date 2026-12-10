package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	gherkin "github.com/cucumber/gherkin/go/v42"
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
	"go.yaml.in/yaml/v3"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/service/runner/report"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
)

const (
	minimal = "Feature: x\n  Scenario: y\n    Given a\n"
	broken  = "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"
)

// Above any run's concurrency.
const testScenarioPoolSize = 16

func newRunner(runner suiteRunner, n int) service.Runner {
	discovery, parser := realDiscovery()
	return newRunnerOf(parser, discovery, runner, noPlugins(), n)
}

func noPlugins() *servicemock.MockBasedPluginService {
	plugins := &servicemock.MockBasedPluginService{}
	plugins.On("List").Return([]model.Plugin(nil))
	return plugins
}

func newRunnerOf(parser service.FeatureParser, discovery service.DiscoveryService, runner suiteRunner, plugins service.PluginService, n int) service.Runner {
	cfg := config.Configuration{Concurrency: n, Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
	appPondPool := newAppPondPool()
	return &planRunner{
		parser: parser, discovery: discovery, runner: runner, plugins: plugins, cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: acceptingFiles(),
		scenarioPondPool: appPondPool.NewSubpool(testScenarioPoolSize), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go,
	}
}

type wantSuite struct {
	scenarios   map[string][]string
	tags        string
	concurrency int
}

func suiteFor(dir string, want wantSuite) any {
	return mock.MatchedBy(func(s suite) bool {
		scenarios := map[string][]string{}
		for _, f := range s.Features {
			path, _ := filepath.Rel(dir, f.Source.Path)
			for _, p := range f.Pickles {
				scenarios[filepath.ToSlash(path)] = append(scenarios[filepath.ToSlash(path)], p.Name)
			}
		}
		return s.RunWorkDir != "" && s.Timeout == 30*time.Minute &&
			s.TagFilter == want.tags && s.Concurrency == want.concurrency &&
			reflect.DeepEqual(scenarios, want.scenarios)
	})
}

func finishEach(outcome model.Outcome) func(mock.Arguments) {
	return func(args mock.Arguments) {
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				s.Publish(model.ScenarioFinishedEvent{Result: model.ScenarioResult{Scenario: model.SourcedPickle{Source: f.Source, Pickle: p}, Outcome: outcome}})
			}
		}
	}
}

func taggedSuite(tags string) any {
	return mock.MatchedBy(func(s suite) bool { return s.TagFilter == tags })
}

func assertOverviewHolds(t *testing.T, reportDir string, want []string) {
	t.Helper()
	for _, w := range want {
		assert.Contains(t, readFile(t, filepath.Join(reportDir, "overview.yaml")), w)
	}
}

func TestPlanRunnerRun(t *testing.T) {
	files := map[string]string{
		"projects/smoke/b.feature":        minimal,
		"projects/smoke/a.feature":        minimal,
		"projects/smoke/team-a/c.feature": minimal,
		"single/deploy.feature":           minimal,
		"projects/broken/a.feature":       minimal,
		"projects/broken/b.feature":       broken,
		"single/two.feature":              "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
		"groups/a.feature":                "Feature: x\n  @sauron_group_g\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
		"groups/b.feature":                "@sauron_group_g\nFeature: x\n  Scenario: three\n    Given c\n",
		"groups/c.feature":                "@sauron_group_h\nFeature: x\n  Scenario: four\n    Given d\n",
	}
	tests := []struct {
		name         string
		plan         service.RunPlan
		setup        func(mockedSuiteRunner *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string)
		wantFeatures []wantFeature
		wantOverview []string
		wantErr      error
		wantMsg      string
	}{
		{
			name: "runs the feature files of a project and of its folders as one suite, with a report",
			plan: newTestPlan(t, "projects/smoke", "out"),
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]model.Plugin(nil)).Once()
				mockedSuiteRunner.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"projects/smoke/a.feature": {"y"}, "projects/smoke/b.feature": {"y"}, "projects/smoke/team-a/c.feature": {"y"}},
					concurrency: 4,
				})).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: model.FeatureSource{Path: "projects/smoke/a.feature", Project: "smoke"}, scenarios: []string{"y"}, outcomes: []model.Outcome{model.OutcomePassed}},
				{source: model.FeatureSource{Path: "projects/smoke/b.feature", Project: "smoke"}, scenarios: []string{"y"}, outcomes: []model.Outcome{model.OutcomePassed}},
				{source: model.FeatureSource{Path: "projects/smoke/team-a/c.feature", Project: "smoke", Dir: "team-a"}, scenarios: []string{"y"}, outcomes: []model.Outcome{model.OutcomePassed}},
			},
		},
		{
			name: "the report names the plugins started when the run starts",
			plan: newTestPlan(t, "single/deploy.feature", "out"),
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]model.Plugin{{Alias: "npm", Name: "npm-plugin", Version: "1.0.0", File: "./plugins/npm"}}).Once()
				mockedSuiteRunner.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"single/deploy.feature": {"y"}},
					concurrency: 4,
				})).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{{source: model.FeatureSource{Path: "single/deploy.feature"}, scenarios: []string{"y"}, outcomes: []model.Outcome{model.OutcomePassed}}},
			wantOverview: []string{"plugin:\n  - {alias: npm, name: npm-plugin, version: 1.0.0, file: ./plugins/npm}\n"},
		},
		{
			name: "a feature file given directly, without a report",
			plan: newTestPlan(t, "single/deploy.feature", ""),
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]model.Plugin(nil)).Once()
				mockedSuiteRunner.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"single/deploy.feature": {"y"}},
					concurrency: 4,
				})).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{{source: model.FeatureSource{Path: "single/deploy.feature"}, scenarios: []string{"y"}, outcomes: []model.Outcome{model.OutcomePassed}}},
		},
		{
			name: "each group is a suite of its own, at concurrency 1, beside the ungrouped suite at the run's; results by file in the order written",
			plan: newTestPlan(t, "groups", ""),
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, dir string) {
				plugins.On("List").Return([]model.Plugin(nil)).Once()
				mockedSuiteRunner.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"groups/a.feature": {"two"}},
					tags:        "~@sauron_group_g&&~@sauron_group_h",
					concurrency: 4,
				})).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
				mockedSuiteRunner.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"groups/a.feature": {"one"}, "groups/b.feature": {"three"}},
					tags:        "@sauron_group_g",
					concurrency: 1,
				})).Run(finishEach(model.OutcomeFailed)).Return(nil).Once()
				mockedSuiteRunner.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"groups/c.feature": {"four"}},
					tags:        "@sauron_group_h",
					concurrency: 1,
				})).Run(finishEach(model.OutcomeSkipped)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: model.FeatureSource{Path: "groups/a.feature", Project: "groups"}, scenarios: []string{"one", "two"}, outcomes: []model.Outcome{model.OutcomeFailed, model.OutcomePassed}},
				{source: model.FeatureSource{Path: "groups/b.feature", Project: "groups"}, scenarios: []string{"three"}, outcomes: []model.Outcome{model.OutcomeFailed}},
				{source: model.FeatureSource{Path: "groups/c.feature", Project: "groups"}, scenarios: []string{"four"}, outcomes: []model.Outcome{model.OutcomeSkipped}},
			},
		},
		{
			name:    "a broken feature file runs nothing",
			plan:    newTestPlan(t, "projects/broken", ""),
			wantMsg: "runner: parser: projects/broken/b.feature",
		},
		{
			name: "a suite runner error fails the run",
			plan: newTestPlan(t, "single/deploy.feature", ""),
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner, plugins *servicemock.MockBasedPluginService, _ string) {
				plugins.On("List").Return([]model.Plugin(nil)).Once()
				mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Return(errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			mockedSuiteRunner := &MockBasedSuiteRunner{}
			plugins := &servicemock.MockBasedPluginService{}
			discovery, parser := realDiscovery()
			svc := newRunnerOf(parser, discovery, mockedSuiteRunner, plugins, 4)
			if tt.setup != nil {
				tt.setup(mockedSuiteRunner, plugins, dir)
			}
			reportDir := tt.plan.ReportDirectory
			if reportDir != "" {
				reportDir = filepath.Join(dir, reportDir)
			}
			plan, recorded := newRecordingPlan(t, filepath.Join(dir, tt.plan.Path), reportDir)

			// Act
			err := svc.Run(t.Context(), plan)

			// Assert
			mockedSuiteRunner.AssertExpectations(t)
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
		mockedSuiteRunner := &MockBasedSuiteRunner{}

		// Act
		err := newRunner(mockedSuiteRunner, 1).Run(t.Context(), newTestPlan(t, filepath.Join(dir, "a.feature"), ""))

		// Assert
		require.ErrorContains(t, err, "runner: run dir")
		_, planLoad := errors.AsType[*service.PlanLoadError](err)
		assert.False(t, planLoad)
		mockedSuiteRunner.AssertExpectations(t)
	})

	t.Run("a run folder that cannot be removed fails the run", func(t *testing.T) {
		// Arrange
		requireUnremovable(t)
		dir := writeFiles(t, map[string]string{"a.feature": minimal})
		t.Setenv("TMPDIR", t.TempDir())
		var locked string
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		mockedSuiteRunner := &MockBasedSuiteRunner{}
		mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).
			Run(func(args mock.Arguments) { locked, _ = makeUnremovable(args.Get(1).(suite).RunWorkDir) }).
			Return(nil).Once()

		// Act
		err := newRunner(mockedSuiteRunner, 1).Run(t.Context(), newTestPlan(t, filepath.Join(dir, "a.feature"), ""))

		// Assert
		require.ErrorContains(t, err, "runner: remove run dir")
		mockedSuiteRunner.AssertExpectations(t)
	})
}

// Run with -race, it also guards that two runs share no state but the scenarios pool.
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
	mockedSuiteRunner := &MockBasedSuiteRunner{}
	mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		s := args.Get(1).(suite)
		mu.Lock()
		roots = append(roots, s.RunWorkDir)
		mu.Unlock()
		assert.DirExists(t, s.RunWorkDir)
		running.Done()
		select {
		case <-both:
		case <-ctx.Done():
			t.Error("the runs' suites did not run at the same time")
		}
		finishEach(model.OutcomePassed)(args)
	}).Return(nil).Twice()
	svc := newRunner(mockedSuiteRunner, 1)
	paths := []string{"a.feature", "b.feature"}
	recorded := make([]func() ([]model.Scenario, []model.ScenarioResult), len(paths))
	errs := make([]error, len(paths))
	var runs sync.WaitGroup

	// Act
	for i, path := range paths {
		var plan service.RunPlan
		plan, recorded[i] = newRecordingPlan(t, filepath.Join(dir, path), "")
		runs.Go(func() {
			errs[i] = svc.Run(t.Context(), plan)
		})
	}
	runs.Wait()

	// Assert
	for i, path := range paths {
		require.NoError(t, errs[i])
		_, results := recorded[i]()
		assert.Equal(t, []wantFeature{{source: model.FeatureSource{Path: path}, scenarios: []string{"y"}, outcomes: []model.Outcome{model.OutcomePassed}}}, featuresOf(dir, results))
	}
	require.Len(t, roots, 2)
	assert.NotEqual(t, roots[0], roots[1])
	for _, root := range roots {
		assert.NoDirExists(t, root)
	}
	mockedSuiteRunner.AssertExpectations(t)
}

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
				mockedSuiteRunner := &MockBasedSuiteRunner{}
				mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					mu.Lock()
					calledAt[args.Get(1).(suite).TagFilter] = time.Since(start)
					mu.Unlock()
					time.Sleep(10 * time.Second)
				}).Return(nil).Twice()

				plan, recorded := newRecordingPlan(t, filepath.Join(dir, "smoke"), "")

				// Act
				err := newRunner(mockedSuiteRunner, limit).Run(t.Context(), plan)

				// Assert
				require.NoError(t, err)
				planned, _ := recorded()
				require.Len(t, planned, 2)
				mockedSuiteRunner.AssertExpectations(t)
				assert.Equal(t, map[string]time.Duration{"@sauron_group_g": 0, "~@sauron_group_g": 0}, calledAt)
			})
		})
	}
}

// The suites, the admission watcher and the bus's subscribers never take the scenarios pool's one worker.
func TestPlanRunnerOnAScenariosPoolOfOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		two := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given a\n"
		dir := writeFiles(t, map[string]string{
			"smoke/g.feature": "@sauron_group_g\n" + two, "smoke/h.feature": "@sauron_group_h\n" + two, "smoke/u.feature": minimal,
		})
		initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Step(`^a$`, func() error { return nil })
		}
		cfg := config.Configuration{Concurrency: 1, Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
		discovery, parser := realDiscovery()
		appPondPool := newAppPondPool()
		svc := &planRunner{
			parser: parser, discovery: discovery, runner: newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer),
			plugins: noPlugins(), cfg: cfg, mask: config.NewSecretMask(cfg), traceFiles: acceptingFiles(),
			scenarioPondPool: appPondPool.NewSubpool(1), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go,
		}

		plan, recorded := newRecordingPlan(t, filepath.Join(dir, "smoke"), filepath.Join(dir, "out"))

		// Act
		err := svc.Run(t.Context(), plan)
		synctest.Wait()

		// Assert
		require.NoError(t, err)
		_, results := recorded()
		require.Len(t, results, 5)
		for _, result := range results {
			assert.Equal(t, model.OutcomePassed, result.Outcome, result.Scenario.Name)
		}
	})
}

// Run with -race, it guards that godog shares no state between suites running at once.
func TestPlanRunnerRunsGodogInParallel(t *testing.T) {
	// Arrange
	feature := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	projects := writeFiles(t, map[string]string{"smoke/a.feature": feature, "smoke/b.feature": feature, "smoke/c.feature": "@sauron_group_g\n" + feature})
	var (
		mu   sync.Mutex
		dirs = map[string]map[string]bool{}
	)
	initializer := func(dir service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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

	plan, recorded := newRecordingPlan(t, filepath.Join(projects, "smoke"), filepath.Join(projects, "out"))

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
			assert.True(t, strings.HasPrefix(filepath.Base(dir), report.FeatureFileBaseName(path)+"-"), "%s is named after %s", dir, path)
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

func TestPlanRunnerRunTraces(t *testing.T) {
	// Arrange
	projects := writeFiles(t, map[string]string{"smoke/a.feature": minimal})
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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
	}).Run(t.Context(), withSource(t, service.RunPlan{Path: filepath.Join(projects, "smoke"), Events: bus}))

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

// An initializer for bubble tests: each scenario calls during with its feature file's name and its own, then sleeps
// for sleep's duration, by default the shorter the later in the file, so with room the later ones finish first.
type probe struct {
	mu     sync.Mutex
	during func(file, scenario string, start bool)
	sleep  func(file, scenario string, line int64) time.Duration
}

func (p *probe) initialize(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Before(func(ctx context.Context, s *godog.Scenario) (context.Context, error) {
		file := report.FeatureFileBaseName(s.Uri)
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

func namesOf(results []model.ScenarioResult) [][]string {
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

// Its per-run pool is not stopped: pond stops a pool through its default pool, which is outside the bubble;
// its idle workers exit on their own.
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
				projects := writeFiles(t, tt.files)
				var running, peak int
				p := &probe{during: func(_, _ string, start bool) {
					if start {
						running++
						peak = max(peak, running)
						return
					}
					running--
				}}

				plan, recorded := newRecordingPlan(t, filepath.Join(projects, "smoke"), "")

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

func TestPlanRunnerRunsAGroupInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		projects := writeFiles(t, map[string]string{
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
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, p.initialize), 4).Run(t.Context(), newTestPlan(t, filepath.Join(projects, "smoke"), ""))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"a:one true", "a:one false", "a:two true", "a:two false", "b:three true", "b:three false"}, events)
	})
}

// Counts the ungrouped scenarios running at once while the group runs and after it ended.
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

func TestPlanRunnerGroupSlotIsGivenBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		six := "Feature: x\n  Scenario: u1\n    Given a\n  Scenario: u2\n    Given a\n  Scenario: u3\n    Given a\n" +
			"  Scenario: u4\n    Given a\n  Scenario: u5\n    Given a\n  Scenario: u6\n    Given a\n"
		projects := writeFiles(t, map[string]string{"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: long\n    Given a\n", "smoke/u.feature": six})
		w := &groupWatch{}
		p := &probe{during: w.see, sleep: func(file, _ string, _ int64) time.Duration {
			if file == "g" {
				return 25 * time.Second
			}
			return 10 * time.Second
		}}

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, p.initialize), 2).Run(t.Context(), newTestPlan(t, filepath.Join(projects, "smoke"), ""))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 1, w.during, "one ungrouped scenario at a time while the group runs")
		assert.Equal(t, 2, w.afterGroup, "two once the group ended")
	})
}

func TestPlanRunnerWaitingScenarioStartsWithItsWholeTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		projects := writeFiles(t, map[string]string{
			"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: g\n    Given takes 20m\n",
			"smoke/h.feature": "@sauron_group_h\nFeature: x\n  Scenario: h\n    Given takes 20m\n",
		})
		var (
			mu   sync.Mutex
			left []time.Duration
		)
		initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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
			Run(t.Context(), withSource(t, service.RunPlan{Path: filepath.Join(projects, "smoke"), Events: bus}))

		// Assert
		require.NoError(t, err)
		var startedAt []time.Duration
		for _, e := range events() {
			if e, ok := e.(model.ScenarioStartedEvent); ok {
				startedAt = append(startedAt, e.At.Sub(start))
			}
		}
		assert.Equal(t, []time.Duration{0, 20 * time.Minute}, startedAt)
		assert.Equal(t, []time.Duration{30 * time.Minute, 30 * time.Minute}, left, "the whole timeout is left once it starts")
		results := resultsOf(events())
		require.Len(t, results, 2)
		for _, result := range results {
			assert.Equal(t, model.OutcomePassed, result.Outcome)
			assert.Equal(t, 20*time.Minute, result.Duration, "its own run, not the wait")
		}
	})
}

func TestPlanRunnerRunFailsOnlyTheFeatureOfAFailingScenario(t *testing.T) {
	// Arrange
	projects := writeFiles(t, map[string]string{
		"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given ok\n  Scenario: two\n    Given fail\n",
		"smoke/b.feature": "Feature: x\n  Scenario: three\n    Given ok\n",
	})
	initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^ok$`, func() error { return nil })
		sc.Step(`^fail$`, func() error { return errBoom })
	}

	plan, recorded := newRecordingPlan(t, filepath.Join(projects, "smoke"), "")

	// Act
	err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 2).Run(t.Context(), plan)

	// Assert
	require.NoError(t, err)
	_, results := recorded()
	assert.Equal(t, [][]model.Outcome{{model.OutcomePassed, model.OutcomeFailed}, {model.OutcomePassed}}, outcomesByFeature(results))
	assert.True(t, slices.ContainsFunc(results, func(r model.ScenarioResult) bool { return r.Outcome != model.OutcomePassed }))
}

func TestPlanRunnerRunCancelled(t *testing.T) {
	// Arrange
	projects := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hooks := &servicemock.MockBasedScenarioInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	allowEveryHook(hooks)

	plan, recorded := newRecordingPlan(t, filepath.Join(projects, "smoke"), "")

	// Act
	err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize), 1).Run(ctx, plan)

	// Assert
	require.NoError(t, err)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "three")
	_, results := recorded()
	require.Len(t, byFeature(results), 1)
	outcomes := make([]model.Outcome, 0, 3)
	for _, s := range results {
		outcomes = append(outcomes, s.Outcome)
	}
	assert.Equal(t, []model.Outcome{model.OutcomeCancelled, model.OutcomeCancelled, model.OutcomeCancelled}, outcomes)
}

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
				projects := writeFiles(t, tt.files)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				hooks := &servicemock.MockBasedScenarioInitializer{}
				hooks.On("BeforeScenario", mock.Anything, mock.Anything).Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
				allowEveryHook(hooks)

				plan, recorded := newRecordingPlan(t, filepath.Join(projects, "smoke"), "")

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize), 1).Run(ctx, plan)

				// Assert
				require.NoError(t, err)
				hooks.AssertNumberOfCalls(t, "BeforeScenario", 1)
				_, results := recorded()
				outcomes := make([]model.Outcome, 0, 2)
				for _, s := range results {
					outcomes = append(outcomes, s.Outcome)
				}
				assert.ElementsMatch(t, []model.Outcome{model.OutcomeCancelled, model.OutcomeCancelled}, outcomes)
			})
		})
	}
}

func TestPlanRunnerRunGroupConflictMessage(t *testing.T) {
	a, b := model.FeatureSource{Path: "a.feature"}, model.FeatureSource{Path: "b.feature"}
	errConflict := errors.New("group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b")
	errSyntax := errors.New("parser: b.feature: (3:5): expected: #EOF")
	feature := func(src model.FeatureSource) model.FeatureFile {
		return model.FeatureFile{Source: src, Pickles: []*messages.Pickle{{Name: "y"}}}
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
			wantMsg: "runner: group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name: "two group errors in a file report the first",
			setup: func(p *servicemock.MockBasedFeatureParser) {
				p.On("Parse", mock.Anything, a).Return(feature(a), errors.Join(errConflict, errors.New("group: scenario is in two groups: a.feature:7"))).Once()
				p.On("Parse", mock.Anything, b).Return(feature(b), nil).Once()
			},
			wantErr: errConflict,
			wantMsg: "runner: group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name: "a later file that cannot be read fails first",
			setup: func(p *servicemock.MockBasedFeatureParser) {
				p.On("Parse", mock.Anything, a).Return(feature(a), errConflict).Once()
				p.On("Parse", mock.Anything, b).Return(model.FeatureFile{}, errSyntax).Once()
			},
			wantErr: errSyntax,
			wantMsg: "runner: parser: b.feature: (3:5): expected: #EOF",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			discovery, parser, mockedSuiteRunner := &servicemock.MockBasedDiscoveryService{}, &servicemock.MockBasedFeatureParser{}, &MockBasedSuiteRunner{}
			plan := newTestPlan(t, "smoke", "")
			discovery.On("Discover", mock.Anything, plan.Source).Return([]model.FeatureSource{a, b}, nil).Once()
			tt.setup(parser)

			// Act
			err := newRunnerOf(parser, discovery, mockedSuiteRunner, noPlugins(), 4).Run(t.Context(), plan)

			// Assert
			discovery.AssertExpectations(t)
			parser.AssertExpectations(t)
			mockedSuiteRunner.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
			require.ErrorIs(t, err, tt.wantErr)
			assert.EqualError(t, err, tt.wantMsg)
			_, planLoad := errors.AsType[*service.PlanLoadError](err)
			assert.True(t, planLoad)
		})
	}
}

func TestPlanRunnerRunTellsAPartialRun(t *testing.T) {
	files := map[string]string{
		"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n",
		"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: two\n    Given b\n",
	}
	tests := []struct {
		name         string
		setup        func(mockedSuiteRunner *MockBasedSuiteRunner)
		wantFeatures []wantFeature
		wantErr      error
		wantMsg      string
	}{
		{
			name: "a suite that fails after its scenarios ran",
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner) {
				mockedSuiteRunner.On("Run", mock.Anything, taggedSuite("~@sauron_group_g")).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
				mockedSuiteRunner.On("Run", mock.Anything, taggedSuite("@sauron_group_g")).Run(finishEach(model.OutcomeFailed)).Return(errBoom).Once()
			},
			wantFeatures: []wantFeature{
				{source: model.FeatureSource{Path: "smoke/a.feature", Project: "smoke"}, scenarios: []string{"one"}, outcomes: []model.Outcome{model.OutcomePassed}},
				{source: model.FeatureSource{Path: "smoke/g.feature", Project: "smoke"}, scenarios: []string{"two"}, outcomes: []model.Outcome{model.OutcomeFailed}},
			},
			wantErr: errBoom,
			wantMsg: "boom",
		},
		{
			name: "a suite that fails before any of its scenarios finished",
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner) {
				mockedSuiteRunner.On("Run", mock.Anything, taggedSuite("~@sauron_group_g")).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
				mockedSuiteRunner.On("Run", mock.Anything, taggedSuite("@sauron_group_g")).Return(errBoom).Once()
			},
			wantFeatures: []wantFeature{
				{source: model.FeatureSource{Path: "smoke/a.feature", Project: "smoke"}, scenarios: []string{"one"}, outcomes: []model.Outcome{model.OutcomePassed}},
			},
			wantErr: errBoom,
			wantMsg: "boom",
		},
		{
			name: "every suite succeeds",
			setup: func(mockedSuiteRunner *MockBasedSuiteRunner) {
				mockedSuiteRunner.On("Run", mock.Anything, taggedSuite("~@sauron_group_g")).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
				mockedSuiteRunner.On("Run", mock.Anything, taggedSuite("@sauron_group_g")).Run(finishEach(model.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: model.FeatureSource{Path: "smoke/a.feature", Project: "smoke"}, scenarios: []string{"one"}, outcomes: []model.Outcome{model.OutcomePassed}},
				{source: model.FeatureSource{Path: "smoke/g.feature", Project: "smoke"}, scenarios: []string{"two"}, outcomes: []model.Outcome{model.OutcomePassed}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			mockedSuiteRunner := &MockBasedSuiteRunner{}
			tt.setup(mockedSuiteRunner)
			bus, events := recordingBus()

			// Act
			err := newRunner(mockedSuiteRunner, 2).Run(t.Context(), withSource(t, service.RunPlan{Path: filepath.Join(dir, "smoke"), Events: bus}))

			// Assert
			mockedSuiteRunner.AssertExpectations(t)
			seen := events()
			assert.Equal(t, tt.wantFeatures, featuresOf(dir, resultsOf(seen)))
			require.NotEmpty(t, seen)
			started, ok := seen[0].(model.RunStartedEvent)
			require.True(t, ok, "the first event is RunStartedEvent")
			planned := make([]string, 0, len(started.Scenarios))
			for _, p := range started.Scenarios {
				planned = append(planned, p.Pickle.Name+" in group "+p.Group)
			}
			assert.Equal(t, []string{"one in group ", "two in group g"}, planned, "every scenario, by feature file, in the order written")
			finished, ok := seen[len(seen)-1].(model.RunFinishedEvent)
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

// "drain" lets the run's other goroutines reach what they wait for, closes drain the first time, then lets them
// see it before the step ends; "still runs" is a step after it.
func drainingSteps(drain chan struct{}) service.ScenarioInitializer {
	var once sync.Once
	return func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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
	outcome model.Outcome
	reason  model.OutcomeReason
}

func outcomesOf(results []model.ScenarioResult) []outcomeOf {
	var got []outcomeOf
	for _, s := range results {
		got = append(got, outcomeOf{name: s.Scenario.Name, outcome: s.Outcome, reason: s.Reason})
	}
	return got
}

func outcomesByFeature(results []model.ScenarioResult) [][]model.Outcome {
	var got [][]model.Outcome
	for _, f := range byFeature(results) {
		var outcomes []model.Outcome
		for _, s := range f {
			outcomes = append(outcomes, s.Outcome)
		}
		got = append(got, outcomes)
	}
	return got
}

var reasonNames = map[model.OutcomeReason]string{
	model.OutcomeReasonDrained: " DRAINED",
}

func scenarioEventsOf(events []model.Event, file string) []string {
	var got []string
	for _, e := range events {
		switch e := e.(type) {
		case model.ScenarioStartedEvent:
			if filepath.Base(e.Scenario.Source.Path) == file {
				got = append(got, "started "+e.Scenario.Name)
			}
		case model.ScenarioFinishedEvent:
			if filepath.Base(e.Result.Scenario.Source.Path) == file {
				got = append(got, fmt.Sprintf("finished %s %s%s", e.Result.Scenario.Name, e.Result.Outcome, reasonNames[e.Result.Reason]))
			}
		}
	}
	return got
}

func countDraining(events []model.Event) int {
	n := 0
	for _, e := range events {
		if _, ok := e.(model.RunDrainingEvent); ok {
			n++
		}
	}
	return n
}

func TestPlanRunnerDrain(t *testing.T) {
	const (
		drained = "Feature: x\n  Scenario: y\n    Given drain\n"
		three   = "Feature: x\n  Scenario: one\n    Given drain\n    And still runs\n  Scenario: two\n    Given drain\n  Scenario: three\n    Given drain\n"
	)
	var (
		passed    = func(name string) outcomeOf { return outcomeOf{name: name, outcome: model.OutcomePassed} }
		cancelled = func(name string) outcomeOf {
			return outcomeOf{name: name, outcome: model.OutcomeCancelled, reason: model.OutcomeReasonDrained}
		}
		// In either order of the files: the scenario that took the slot ran, the one that waited never started.
		ranAndWaited = [][]string{{"started y", "finished y PASSED"}, {"finished y CANCELLED DRAINED"}}
	)
	tests := []struct {
		name       string
		limit      int
		files      map[string]string
		want       []outcomeOf
		wantEvents [][]string
	}{
		{
			name:  "the running scenario finishes its steps and passes; the ones not yet initialised are cancelled",
			limit: 1,
			files: map[string]string{"smoke/a.feature": three},
			want:  []outcomeOf{passed("one"), cancelled("two"), cancelled("three")},
		},
		{
			name:  "a group admits no further scenario",
			limit: 1,
			files: map[string]string{"smoke/a.feature": "@sauron_group_g\n" + three},
			want:  []outcomeOf{passed("one"), cancelled("two"), cancelled("three")},
		},
		{
			name:       "a group's scenario waiting for the slot is cancelled",
			limit:      1,
			files:      map[string]string{"smoke/a.feature": "@sauron_group_g\n" + drained, "smoke/b.feature": "@sauron_group_h\n" + drained},
			want:       []outcomeOf{passed("y"), cancelled("y")},
			wantEvents: ranAndWaited,
		},
		{
			name:       "an ungrouped scenario waiting for the slot beside a group is cancelled",
			limit:      1,
			files:      map[string]string{"smoke/a.feature": drained, "smoke/b.feature": "@sauron_group_h\n" + drained},
			want:       []outcomeOf{passed("y"), cancelled("y")},
			wantEvents: ranAndWaited,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				projects := writeFiles(t, tt.files)
				drain := make(chan struct{})
				bus, events := recordingBus()

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, drainingSteps(drain)), tt.limit).
					Run(t.Context(), withSource(t, service.RunPlan{Path: filepath.Join(projects, "smoke"), Events: bus, Drain: drain}))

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

func TestPlanRunnerDrainThenCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		projects := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given drain and wait\n  Scenario: two\n    Given drain and wait\n"})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		drain := make(chan struct{})
		var interruptedAfter time.Duration
		initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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
			Run(ctx, withSource(t, service.RunPlan{Path: filepath.Join(projects, "smoke"), Events: bus, Drain: drain}))

		// Assert
		require.NoError(t, err)
		assert.Equal(t, time.Minute, interruptedAfter, "the step ends at the cancel")
		results := resultsOf(events())
		require.Len(t, byFeature(results), 1)
		require.Len(t, results, 2)
		result := results[0]
		assert.Equal(t, model.OutcomeCancelled, result.Outcome)
		assert.ErrorIs(t, result.Err, context.Canceled)
		assert.Equal(t, []outcomeOf{
			{name: "one", outcome: model.OutcomeCancelled},
			{name: "two", outcome: model.OutcomeCancelled, reason: model.OutcomeReasonDrained},
		}, outcomesOf(results), "the scenario not started at the drain stays Drained after the cancel")
		assert.Equal(t, 1, countDraining(events()), "RunDrainingEvent once")
	})
}

// In a bubble, so the watcher of a drain that never comes must still exit with the run.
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
				projects := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given still runs\n  Scenario: two\n    Given still runs\n"})
				bus, events := recordingBus()

				// Act
				err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, drainingSteps(make(chan struct{}))), 1).
					Run(t.Context(), withSource(t, service.RunPlan{Path: filepath.Join(projects, "smoke"), Events: bus, Drain: tt.drain}))

				// Assert
				require.NoError(t, err)
				assert.Equal(t, []outcomeOf{
					{name: "one", outcome: model.OutcomePassed},
					{name: "two", outcome: model.OutcomePassed},
				}, outcomesOf(resultsOf(events())))
				assert.Zero(t, countDraining(events()))
			})
		})
	}
}

// Every scenario takes the same second, so they finish at once.
func TestRunSubscribersSeeOneOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var content strings.Builder
		content.WriteString("Feature: x\n")
		for i := range 16 {
			fmt.Fprintf(&content, "  Scenario: s%d\n    Given a\n", i)
		}
		dir := writeFiles(t, map[string]string{"smoke/a.feature": content.String()})
		initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Step(`^a$`, func() { time.Sleep(time.Second) })
		}
		bus, first := recordingBus()
		record, second := recordEvents()
		attachTo(bus, record)

		// Act
		err := newRunner(newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer), 8).
			Run(t.Context(), withSource(t, service.RunPlan{Path: filepath.Join(dir, "smoke"), Events: bus}))

		// Assert
		require.NoError(t, err)
		events := first()
		require.Len(t, resultsOf(events), 16)
		require.NotEmpty(t, events)
		assert.Equal(t, events, second())
		assert.IsType(t, model.RunFinishedEvent{}, events[len(events)-1])
	})
}

const (
	reportDeployFeature = `Feature: Deploy

  Background:
    Given the project "group/x"

  @sauron_group_db @slow
  Scenario: Deploys on tag
    * a tag is pushed
    And the tag is signed by:
      | key  | value   |
      | algo | ed25519 |
    When the pipeline runs with:
      """
      stages: all
      """
    Then the pipeline succeeds
    But no job is retried
`
	reportSmokeFeature = `Feature: Smoke

  Scenario: Answers on /health
    Given the service is up
    Then the health endpoint answers

  Scenario: Has no steps
`
	reportTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	// The configuration's secrets, which no report file may hold, and a parameter, which is not one.
	reportToken          = "glpat-s3cr3t-token"
	reportPluginPassword = "plugin-s3cr3t"
	reportParameterName  = "release_token"
	reportParameterValue = "p4ram-value"
)

var (
	reportBuildInfo = config.BuildInfo{Name: "sauron", Version: "1.4.0", Hash: "abc1234"}
	errPipeline     = errors.New("gitlab: pipeline 123: failed\njob deploy: exit 1")
)

func reportConfig() config.Configuration {
	return config.Configuration{
		Repository:  config.Repository{Kind: "gitlab", URL: "https://gitlab.local", Token: reportToken},
		Engines:     map[string]config.Engine{"ci": {Ref: "repository", Default: true}},
		Execution:   config.Execution{ScenarioTimeout: 30 * time.Minute},
		Concurrency: 2,
		Parameters:  map[string]string{reportParameterName: reportParameterValue},
		Plugins:     map[string]config.Plugin{"acme": {File: "/opt/sauron/acme", Settings: map[string]any{"password": reportPluginPassword}}},
	}
}

// As service/discovery does: each scenario in the group of its group tag, each step with its keyword as written.
func godogFeature(t *testing.T, path, content string) model.FeatureFile {
	t.Helper()
	var next int
	newID := func() string {
		next++
		return strconv.Itoa(next)
	}
	doc, err := gherkin.ParseGherkinDocument(strings.NewReader(content), newID)
	require.NoError(t, err)
	written := map[string]string{}
	for _, child := range doc.Feature.Children {
		var steps []*messages.Step
		switch {
		case child.Background != nil:
			steps = child.Background.Steps
		case child.Scenario != nil:
			steps = child.Scenario.Steps
		}
		for _, s := range steps {
			written[s.Id] = strings.TrimSpace(s.Keyword)
		}
	}
	feature := model.FeatureFile{
		Source: model.FeatureSource{Path: path}, Contents: []byte(content), Pickles: gherkin.Pickles(*doc, path, newID),
		GroupByPickleID: map[string]string{}, KeywordByStepID: map[string]string{},
	}
	for _, p := range feature.Pickles {
		for _, tag := range p.Tags {
			if g, ok := strings.CutPrefix(tag.Name, service.GroupTagPrefix); ok {
				feature.GroupByPickleID[p.Id] = g
			}
		}
		for _, s := range p.Steps {
			feature.KeywordByStepID[s.Id] = written[s.AstNodeIds[0]]
		}
	}
	return feature
}

func acceptingFiles() *MockBasedTraceFileRouter {
	router := &MockBasedTraceFileRouter{}
	router.On("Open", mock.Anything, mock.Anything).Return(nil).Maybe()
	router.On("Close", mock.Anything).Return(nil).Maybe()
	return router
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(content)
}

func readTree(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	require.NoError(t, filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b.WriteString(readFile(t, path))
		return nil
	}))
	return b.String()
}

func assertNoSecret(t *testing.T, content string) {
	t.Helper()
	for _, secret := range []string{reportToken, reportPluginPassword} {
		assert.NotContains(t, content, secret)
	}
}

func newReportRunner(runner suiteRunner) service.Runner {
	discovery, parser := realDiscovery()
	appPondPool := newAppPondPool()
	return &planRunner{parser: parser, discovery: discovery, runner: runner, plugins: noPlugins(), cfg: reportConfig(), mask: config.NewSecretMask(reportConfig()), traceFiles: acceptingFiles(), scenarioPondPool: appPondPool.NewSubpool(testScenarioPoolSize), suitePondPool: appPondPool.NewSubpool(0), submitToAppPondPool: appPondPool.Go}
}

// Runs before, then publishes, as the suite, that each of its scenarios finished as result says.
func finishAfter(before func(), result model.ScenarioResult) func(mock.Arguments) {
	return func(args mock.Arguments) {
		before()
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				result.Scenario = model.SourcedPickle{Source: f.Source, Pickle: p}
				s.Publish(model.ScenarioFinishedEvent{Result: result, At: time.Now()})
			}
		}
	}
}

func TestPlanRunnerRefusesANonEmptyReportDirectory(t *testing.T) {
	leaked := model.ScenarioResult{Outcome: model.OutcomeFailed, Err: fmt.Errorf("gitlab: 401 for %s", reportToken)}
	finishLeaking := func(mockedSuiteRunner *MockBasedSuiteRunner) {
		mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(finishAfter(func() {}, leaked)).Return(nil).Once()
	}
	tests := []struct {
		name      string
		existing  map[string]string
		mkdir     string
		reportDir string
		setup     func(mockedSuiteRunner *MockBasedSuiteRunner)
		wantErr   error
		wantMsg   string
	}{
		{
			name: "a folder holding a file is refused before any scenario", existing: map[string]string{"out/old.txt": "kept"}, reportDir: "out",
			setup: func(*MockBasedSuiteRunner) {}, wantErr: fs.ErrExist, wantMsg: "not empty",
		},
		{
			name: "a folder holding an empty folder is refused", mkdir: "out/old", reportDir: "out",
			setup: func(*MockBasedSuiteRunner) {}, wantErr: fs.ErrExist, wantMsg: "not empty",
		},
		{
			name: "a file in place of the folder is refused", existing: map[string]string{"out": "a file"}, reportDir: "out",
			setup: func(*MockBasedSuiteRunner) {}, wantErr: pkgfs.ErrNotDir, wantMsg: "runner: report: not a directory",
		},
		{name: "an absent folder is created, and its parents", reportDir: "out/runs/1", setup: finishLeaking},
		{name: "an empty folder is taken", mkdir: "out", reportDir: "out", setup: finishLeaking},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			files := map[string]string{"deploy.feature": reportDeployFeature}
			maps.Copy(files, tt.existing)
			dir := writeFiles(t, files)
			require.NoError(t, os.MkdirAll(filepath.Join(dir, filepath.FromSlash(tt.mkdir)), 0o755))
			mockedSuiteRunner := &MockBasedSuiteRunner{}
			tt.setup(mockedSuiteRunner)
			bus, events := recordingBus()
			reportDir := filepath.Join(dir, filepath.FromSlash(tt.reportDir))
			plan := withSource(t, service.RunPlan{Path: filepath.Join(dir, "deploy.feature"), ReportDirectory: reportDir, Events: bus})

			// Act
			err := newReportRunner(mockedSuiteRunner).Run(t.Context(), plan)

			// Assert
			mockedSuiteRunner.AssertExpectations(t)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Empty(t, events(), "nothing ran")
				mockedSuiteRunner.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.FileExists(t, filepath.Join(reportDir, "overview.yaml"))
			report := readTree(t, reportDir)
			assert.Contains(t, report, "gitlab: 401 for ***", "the report is written behind the secret mask")
			assertNoSecret(t, report)
		})
	}
}

func TestPlanRunnerFailsWhenTheReportCannotBeWritten(t *testing.T) {
	requireUnremovable(t)
	passed := model.ScenarioResult{Outcome: model.OutcomePassed}
	tests := []struct {
		name   string
		result model.ScenarioResult
		// The folder of the report that cannot be written once the run started; "" for the whole report.
		locked    string
		wantState model.State
		wantErr   error
		wantMsg   string
	}{
		{name: "a passed scenario stays passed", result: passed, wantErr: fs.ErrPermission, wantMsg: "report"},
		{
			name:    "a failed scenario stays failed, never errored",
			result:  model.ScenarioResult{Outcome: model.OutcomeFailed, Err: errPipeline},
			wantErr: fs.ErrPermission, wantMsg: "report",
		},
		{
			name:   "the run's overview, still writable, says the run errored with the write's error",
			result: passed, locked: "deploy", wantState: model.StateErrored,
			wantErr: fs.ErrPermission, wantMsg: "report",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"deploy.feature": reportDeployFeature})
			reportDir := filepath.Join(dir, "out")
			locked := filepath.Join(reportDir, tt.locked)
			t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
			// The suite waits until the report's subscriber has written the run's start; from then on,
			// nothing under locked can be written.
			lockReport := func() {
				assert.Eventually(t, func() bool {
					started, _ := filepath.Glob(filepath.Join(reportDir, "*", "*", "bdd.txt"))
					return len(started) > 0
				}, 5*time.Second, time.Millisecond)
				_ = os.Chmod(locked, 0o000)
			}
			mockedSuiteRunner := &MockBasedSuiteRunner{}
			mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(finishAfter(lockReport, tt.result)).Return(nil).Once()
			bus, events := recordingBus()
			plan := withSource(t, service.RunPlan{Path: filepath.Join(dir, "deploy.feature"), ReportDirectory: reportDir, Events: bus})

			// Act
			err := newReportRunner(mockedSuiteRunner).Run(t.Context(), plan)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, tt.wantMsg)
			notified := resultsOf(events())
			require.Len(t, notified, 1)
			assert.Equal(t, tt.result.Outcome, notified[0].Outcome)
			assert.Equal(t, tt.result.Err, notified[0].Err)
			if tt.wantState == "" {
				return
			}
			var overview struct {
				State model.State `yaml:"state"`
				Error string      `yaml:"error"`
			}
			require.NoError(t, yaml.Unmarshal([]byte(readFile(t, filepath.Join(reportDir, "overview.yaml"))), &overview))
			assert.Equal(t, tt.wantState, overview.State)
			assert.Contains(t, overview.Error, err.Error())
		})
	}
}

func TestPlanRunnerRunReadsThroughTheSource(t *testing.T) {
	// Arrange
	errStop := errors.New("stop")
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	plan := newTestPlan(t, "https://example.com/smoke.git", "")
	plan.Source = service.NewProjectSource(model.Project{Name: "smoke"}, root, nil)
	discovery := &servicemock.MockBasedDiscoveryService{}
	discovery.On("Discover", mock.Anything, plan.Source).Return(nil, errStop).Once()

	// Act
	err = newRunnerOf(&servicemock.MockBasedFeatureParser{}, discovery, &MockBasedSuiteRunner{}, noPlugins(), 1).Run(t.Context(), plan)

	// Assert
	discovery.AssertExpectations(t)
	assert.EqualError(t, err, "runner: stop")
}

// Opening the project, and refusing a path that does not exist, is the caller's.
func TestPlanRunnerRefusesAPlanWithNoSource(t *testing.T) {
	// Arrange
	discovery := &servicemock.MockBasedDiscoveryService{}
	plan := newTestPlan(t, "smoke", "")
	plan.Source = nil

	// Act
	err := newRunnerOf(&servicemock.MockBasedFeatureParser{}, discovery, &MockBasedSuiteRunner{}, noPlugins(), 1).Run(t.Context(), plan)

	// Assert
	require.ErrorIs(t, err, errNoSource)
	discovery.AssertNotCalled(t, "Discover", mock.Anything, mock.Anything)
}

func TestPlanRunnerRunsTheSelection(t *testing.T) {
	files := map[string]string{
		"worktree/a.feature":      "Feature: a\n  Scenario: Deploy\n    Given a\n  Scenario: Rollback\n    Given a\n  Scenario: Deploy\n    Given b\n",
		"worktree/b.feature":      "Feature: b\n  Scenario: Other\n    Given a\n",
		"worktree/c.feature":      broken,
		"worktree/team/b.feature": "Feature: tb\n  Scenario: Team\n    Given a\n",
	}
	tests := []struct {
		name      string
		selection model.Selection
		want      []string
	}{
		{name: "nil runs every scenario of every file", selection: nil, want: []string{"smoke/a.feature: Deploy", "smoke/a.feature: Rollback", "smoke/a.feature: Deploy", "smoke/b.feature: Other", "smoke/team/b.feature: Team"}},
		{name: "a file's scenarios by name, every match, an unparsable file never read", selection: model.Selection{"a.feature": {"Deploy"}}, want: []string{"smoke/a.feature: Deploy", "smoke/a.feature: Deploy"}},
		{name: "a whole file: a bare name is the root's only", selection: model.Selection{"b.feature": nil}, want: []string{"smoke/b.feature: Other"}},
		{name: "a folder's file by its path", selection: model.Selection{"team/b.feature": {"Team"}}, want: []string{"smoke/team/b.feature: Team"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			if tt.selection == nil {
				require.NoError(t, os.Remove(filepath.Join(dir, "worktree", "c.feature")))
			}
			root, err := os.OpenRoot(filepath.Join(dir, "worktree"))
			require.NoError(t, err)
			t.Cleanup(func() { _ = root.Close() })
			mockedSuiteRunner := &MockBasedSuiteRunner{}
			mockedSuiteRunner.On("Run", mock.Anything, mock.Anything).Run(finishEach(model.OutcomePassed)).Return(nil)
			bus, events := recordingBus()
			plan := service.RunPlan{Path: "https://example.com/smoke.git", Events: bus, Selection: tt.selection,
				Source: service.NewProjectSource(model.Project{Name: "smoke", URI: "https://example.com/smoke.git"}, root, nil)}

			// Act
			err = newRunner(mockedSuiteRunner, 2).Run(t.Context(), plan)

			// Assert
			require.NoError(t, err)
			seen := events()
			started, ok := seen[0].(model.RunStartedEvent)
			require.True(t, ok, "the first event is RunStartedEvent")
			assert.Equal(t, "https://example.com/smoke.git", started.Path)
			planned := make([]string, 0, len(started.Scenarios))
			for _, sc := range started.Scenarios {
				planned = append(planned, sc.Pickle.Source.DisplayPath()+": "+sc.Pickle.Name)
			}
			assert.Equal(t, tt.want, planned)
		})
	}
}
