package execution

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/service/mock"
)

const (
	minimal = "Feature: x\n  Scenario: y\n    Given a\n"
	broken  = "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"
)

// newService is the execution service on runner, with a limit of n scenarios at once.
func newService(runner suiteRunner, n int) service.ExecutionService {
	discovery, parser := realDiscovery()
	return newServiceOf(parser, discovery, runner, n)
}

func newServiceOf(parser service.FeatureParser, discovery service.DiscoveryService, runner suiteRunner, n int) service.ExecutionService {
	cfg := config.Configuration{Execution: config.Execution{Concurrency: n, ScenarioTimeout: 30 * time.Minute}}
	return &executionService{parser: parser, discovery: discovery, runner: runner, cfg: cfg, mask: config.NewSecretMask(cfg), router: acceptingRouter()}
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

// finishEach tells the suite's monitor that each of its scenarios finished with outcome.
func finishEach(outcome service.Outcome) func(mock.Arguments) {
	return func(args mock.Arguments) {
		s := args.Get(1).(suite)
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				s.Monitor.Notify(service.ScenarioFinished{Result: service.ScenarioResult{Scenario: service.Scenario{Source: f.Source, Pickle: p}, Outcome: outcome}})
			}
		}
	}
}

func taggedSuite(tags string) any {
	return mock.MatchedBy(func(s suite) bool { return s.Tags == tags })
}

func TestExecutionServiceRun(t *testing.T) {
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
		plan         service.ExecutionPlan
		setup        func(exec *MockBasedSuiteRunner, dir string)
		wantFeatures []wantFeature
		wantErr      error
		wantMsg      string
	}{
		{
			name: "runs the feature files of a collection as one suite, with a report",
			plan: service.ExecutionPlan{Path: "collections/smoke", ReportDir: "out"},
			setup: func(exec *MockBasedSuiteRunner, dir string) {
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
			name: "a feature file given directly, without a report",
			plan: service.ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedSuiteRunner, dir string) {
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"single/deploy.feature": {"y"}},
					concurrency: 4,
				})).Run(finishEach(service.OutcomePassed)).Return(nil).Once()
			},
			wantFeatures: []wantFeature{{source: service.Source{Path: "single/deploy.feature"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}}},
		},
		{
			name: "each group is a suite of its own, at concurrency 1, beside the ungrouped suite, which leaves a permit to each; results by file in the order written",
			plan: service.ExecutionPlan{Path: "groups"},
			setup: func(exec *MockBasedSuiteRunner, dir string) {
				exec.On("Run", mock.Anything, suiteFor(dir, wantSuite{
					scenarios:   map[string][]string{"groups/a.feature": {"two"}},
					tags:        "~@sauron_group_g&&~@sauron_group_h",
					concurrency: 2,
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
			plan:    service.ExecutionPlan{Path: "absent"},
			wantErr: fs.ErrNotExist,
		},
		{
			name:    "a broken feature file runs nothing",
			plan:    service.ExecutionPlan{Path: "collections/broken"},
			wantMsg: "execution: parser: collections/broken/b.feature",
		},
		{
			name: "a suite runner error fails the run",
			plan: service.ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedSuiteRunner, _ string) {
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
			if tt.setup != nil {
				tt.setup(exec, dir)
			}
			plan := tt.plan
			plan.Path = filepath.Join(dir, plan.Path)
			if plan.ReportDir != "" {
				plan.ReportDir = filepath.Join(dir, plan.ReportDir)
			}

			// Act
			got, err := newService(exec, 4).Run(t.Context(), plan)

			// Assert
			exec.AssertExpectations(t)
			if tt.wantErr != nil || tt.wantMsg != "" {
				require.Error(t, err)
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
				}
				assert.Contains(t, strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), ""), tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantFeatures, featuresOf(dir, got.Results))
		})
	}
}

func TestExecutionServiceRunDir(t *testing.T) {
	t.Run("a run folder that cannot be made runs nothing", func(t *testing.T) {
		// Arrange
		dir := writeFiles(t, map[string]string{"a.feature": minimal})
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
		exec := &MockBasedSuiteRunner{}

		// Act
		_, err := newService(exec, 1).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "a.feature")})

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
		_, err := newService(exec, 1).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "a.feature")})

		// Assert
		require.ErrorContains(t, err, "execution: remove run dir")
		exec.AssertExpectations(t)
	})
}

// TestExecutionServiceRunTwice runs two Runs on one service at once, at a limit of 1, each a
// group whose suite runs until both do: with permits shared between the runs, one run's suite
// would queue behind the other's, and the two would never overlap. Run with -race, it also
// guards that the runs share no other state.
func TestExecutionServiceRunTwice(t *testing.T) {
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
	svc := newService(exec, 1)
	paths := []string{"a.feature", "b.feature"}
	results := make([]*service.ExecutionResult, len(paths))
	errs := make([]error, len(paths))
	var runs sync.WaitGroup

	// Act
	for i, path := range paths {
		runs.Go(func() {
			results[i], errs[i] = svc.Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, path)})
		})
	}
	runs.Wait()

	// Assert
	for i, path := range paths {
		require.NoError(t, errs[i])
		assert.Equal(t, []wantFeature{{source: service.Source{Path: path}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}}}, featuresOf(dir, results[i].Results))
	}
	require.Len(t, roots, 2)
	assert.NotEqual(t, roots[0], roots[1])
	for _, root := range roots {
		assert.NoDirExists(t, root)
	}
	exec.AssertExpectations(t)
}

// TestExecutionServiceRunsSuitesAtOnce runs, in a bubble, the ungrouped suite and the group
// "g", each taking 10s: at once when their permits fit in the limit, else the group first.
func TestExecutionServiceRunsSuitesAtOnce(t *testing.T) {
	tests := []struct {
		name         string
		limit        int
		wantCalledAt map[string]time.Duration
	}{
		{
			name:         "both permits fit: the suites run at once",
			limit:        2,
			wantCalledAt: map[string]time.Duration{"g": 0, ungrouped: 0},
		},
		{
			name:         "at a limit of 1 the group runs first, then the ungrouped suite",
			limit:        1,
			wantCalledAt: map[string]time.Duration{"g": 0, ungrouped: 10 * time.Second},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				dir := writeFiles(t, admissionFiles(ungrouped, "g"))
				clock := newSuiteClock(tt.limit)
				exec := &MockBasedSuiteRunner{}
				for _, name := range []string{ungrouped, "g"} {
					exec.On("Run", mock.Anything, namedSuite(name)).Run(clock.run(name, 10*time.Second, nil)).Return(nil).Once()
				}

				// Act
				got, err := newService(exec, tt.limit).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "smoke")})

				// Assert
				require.NoError(t, err)
				require.Len(t, got.Planned, 2)
				exec.AssertExpectations(t)
				assert.Equal(t, tt.wantCalledAt, clock.calledAt)
			})
		})
	}
}

// TestExecutionServiceRunsGodogInParallel runs the ungrouped suite and a group at once, on
// the real executor: run with -race, it guards that godog shares no state between them.
// Each scenario's folder is in its own feature file's folder, in the run's folder.
func TestExecutionServiceRunsGodogInParallel(t *testing.T) {
	// Arrange
	feature := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	collections := writeFiles(t, map[string]string{"smoke/a.feature": feature, "smoke/b.feature": feature, "smoke/c.feature": "@sauron_group_g\n" + feature})
	var (
		mu   sync.Mutex
		dirs = map[string]map[string]bool{}
	)
	initializer := func(dir service.FeatureDir, _ service.FactsReporter, sc *godog.ScenarioContext) {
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

	// Act
	got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, initializer), 3).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke"), ReportDir: filepath.Join(collections, "out")})

	// Assert
	require.NoError(t, err)
	features := byFeature(got.Results)
	require.Len(t, features, 3)
	require.Len(t, dirs, 3)
	for path, folders := range dirs {
		require.Len(t, folders, 1, "the scenarios of %s share its folder", path)
		for dir := range folders {
			assert.True(t, strings.HasPrefix(filepath.Base(dir), featureName(path)+"-"), "%s is named after %s", dir, path)
			assert.True(t, strings.HasPrefix(filepath.Base(filepath.Dir(dir)), "sauron-"), "%s is in the run's folder", dir)
			assert.NoDirExists(t, filepath.Dir(dir), "the run's folder is removed after it")
		}
	}
	for _, f := range features {
		names := make([]string, 0, len(f))
		for _, s := range f {
			assert.ErrorIs(t, s.Err, service.ErrNotImplemented)
			names = append(names, s.Scenario.Name)
		}
		assert.Equal(t, []string{"one", "two", "three"}, names, "the scenarios of %s, in the order written", f[0].Scenario.Source.Path)
	}
}

// TestExecutionServiceRunTraces builds the service as the graph does: a scenario's trace is
// recorded on the tracer the service was given, and ScenarioStarted carries its id.
func TestExecutionServiceRunTraces(t *testing.T) {
	// Arrange
	collections := writeFiles(t, map[string]string{"smoke/a.feature": minimal})
	recorder := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	initializer := func(_ service.FeatureDir, _ service.FactsReporter, sc *godog.ScenarioContext) {
		sc.Step(`^a$`, func() error { return nil })
	}
	cfg := config.Configuration{Execution: config.Execution{Concurrency: 1, ScenarioTimeout: 30 * time.Minute}}
	monitor, events := recordEvents()
	discovery, parser := realDiscovery()

	// Act
	_, err := newExecutionService(parser, discovery, zap.NewNop(), tracer, initializer, config.BuildInfo{}, cfg, config.NewSecretMask(cfg), nil).
		Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke"), Monitor: monitor})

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

func (p *probe) initialize(_ service.FeatureDir, _ service.FactsReporter, sc *godog.ScenarioContext) {
	sc.Before(func(ctx context.Context, s *godog.Scenario) (context.Context, error) {
		file := featureName(s.Uri)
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

// TestExecutionServiceRunsScenariosInPermits runs in a bubble and counts the scenarios
// running at once. Its per-run pool is not stopped: pond stops a pool through its default
// pool, which is outside the bubble; its idle workers exit on their own.
func TestExecutionServiceRunsScenariosInPermits(t *testing.T) {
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
			name:  "more groups than permits: the ungrouped suite keeps one, and never more than the limit",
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

				// Act
				got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, p.initialize), tt.limit).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke")})

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantPeak, peak)
				assert.Equal(t, tt.wantNames, namesOf(got.Results))
			})
		})
	}
}

// TestExecutionServiceRunsAGroupInOrder runs a group spread over two feature files, the
// earlier scenarios the longer: they still run one at a time, in the order written.
func TestExecutionServiceRunsAGroupInOrder(t *testing.T) {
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
		_, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, p.initialize), 4).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke")})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"a:one true", "a:one false", "a:two true", "a:two false", "b:three true", "b:three false"}, events)
	})
}

// groupWatch counts, for TestExecutionServiceGroupPermitIsNotLent, the ungrouped scenarios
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

// TestExecutionServiceGroupPermitIsNotLent runs, in a bubble at a limit of 2, a group whose
// one scenario takes 25s beside six ungrouped scenarios of 10s each: the ungrouped scenarios
// run one at a time while the group runs, and still after it ended, since the group's permit
// is not lent to the ungrouped suite.
func TestExecutionServiceGroupPermitIsNotLent(t *testing.T) {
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
		_, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, p.initialize), 2).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke")})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 1, w.during, "one ungrouped scenario at a time while the group runs")
		assert.Equal(t, 1, w.afterGroup, "still one once the group ended")
	})
}

// TestExecutionServiceGroupHoldsItsPermit runs, in a bubble at a limit of 1, a group of two
// scenarios beside an ungrouped one: the group is admitted first, its scenarios run one after
// the other, then the ungrouped suite.
func TestExecutionServiceGroupHoldsItsPermit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		collections := writeFiles(t, map[string]string{
			"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: g1\n    Given a\n  Scenario: g2\n    Given a\n",
			"smoke/u.feature": "Feature: x\n  Scenario: u1\n    Given a\n",
		})
		var started []string
		p := &probe{during: func(_, scenario string, start bool) {
			if start {
				started = append(started, scenario)
			}
		}}

		// Act
		_, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, p.initialize), 1).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke")})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"g1", "g2", "u1"}, started)
	})
}

// TestExecutionServiceQueuedSuiteStartsWithItsWholeTimeout runs, in a bubble at a limit of 1,
// the group g, whose scenario takes 20m, then the group h, queued behind it: h's scenario
// waits outside its 30m timeout and outside its duration.
func TestExecutionServiceQueuedSuiteStartsWithItsWholeTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		collections := writeFiles(t, map[string]string{
			"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: long\n    Given takes 20m\n",
			"smoke/h.feature": "@sauron_group_h\nFeature: x\n  Scenario: short\n    Given takes 1m\n",
		})
		var left time.Duration
		initializer := func(_ service.FeatureDir, _ service.FactsReporter, sc *godog.ScenarioContext) {
			sc.Step(`^takes (\d+)m$`, func(ctx context.Context, minutes int) error {
				if deadline, ok := ctx.Deadline(); ok && minutes == 1 {
					left = time.Until(deadline)
				}
				time.Sleep(time.Duration(minutes) * time.Minute)
				return nil
			})
		}
		monitor, events := recordEvents()
		start := time.Now()

		// Act
		got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, initializer), 1).
			Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke"), Monitor: monitor})

		// Assert
		require.NoError(t, err)
		var short []string
		for _, e := range events() {
			switch e := e.(type) {
			case service.ScenarioWaiting:
				short = append(short, fmt.Sprintf("%s waiting %s", e.At.Sub(start), e.Scenario.Name))
			case service.ScenarioStarted:
				if e.Scenario.Name == "short" {
					short = append(short, fmt.Sprintf("%s started %s", e.At.Sub(start), e.Scenario.Name))
				}
			}
		}
		assert.Equal(t, []string{"0s waiting short", "20m0s started short"}, short)
		assert.Equal(t, 30*time.Minute, left, "the whole timeout is left once it starts")
		require.Len(t, got.Results, 2)
		assert.Equal(t, service.OutcomePassed, got.Results[1].Outcome)
		assert.Equal(t, time.Minute, got.Results[1].Duration, "its own run, not the wait")
	})
}

func TestExecutionServiceRunFailsOnlyTheFeatureOfAFailingScenario(t *testing.T) {
	// Arrange
	collections := writeFiles(t, map[string]string{
		"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given ok\n  Scenario: two\n    Given fail\n",
		"smoke/b.feature": "Feature: x\n  Scenario: three\n    Given ok\n",
	})
	initializer := func(_ service.FeatureDir, _ service.FactsReporter, sc *godog.ScenarioContext) {
		sc.Step(`^ok$`, func() error { return nil })
		sc.Step(`^fail$`, func() error { return errBoom })
	}

	// Act
	got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, initializer), 2).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke")})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, [][]service.Outcome{{service.OutcomePassed, service.OutcomeFailed}, {service.OutcomePassed}}, outcomesByFeature(got.Results))
	assert.False(t, got.Passed())
}

// TestExecutionServiceRunCancelled cancels the run during the first scenario, with room
// for one at a time: the running scenario is cancelled, and the scenarios still queued are
// cancelled without a hook run.
func TestExecutionServiceRunCancelled(t *testing.T) {
	// Arrange
	collections := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hooks := &servicemock.MockBasedScenarioInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	allow(hooks)

	// Act
	got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize), 1).Run(ctx, service.ExecutionPlan{Path: filepath.Join(collections, "smoke")})

	// Assert
	require.NoError(t, err)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "three")
	require.Len(t, byFeature(got.Results), 1)
	outcomes := make([]service.Outcome, 0, 3)
	for _, s := range got.Results {
		outcomes = append(outcomes, s.Outcome)
	}
	assert.Equal(t, []service.Outcome{service.OutcomeCancelled, service.OutcomeCancelled, service.OutcomeCancelled}, outcomes)
}

// TestExecutionServiceRunCancelledWhileWaiting runs two suites with room for one: the scenario
// of the suite admitted first cancels the run, and the other suite, queued for the permit, is
// cancelled without running a hook.
func TestExecutionServiceRunCancelledWhileWaiting(t *testing.T) {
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

				// Act
				got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize), 1).Run(ctx, service.ExecutionPlan{Path: filepath.Join(collections, "smoke")})

				// Assert
				require.NoError(t, err)
				hooks.AssertNumberOfCalls(t, "BeforeScenario", 1)
				outcomes := make([]service.Outcome, 0, 2)
				for _, s := range got.Results {
					outcomes = append(outcomes, s.Outcome)
				}
				assert.ElementsMatch(t, []service.Outcome{service.OutcomeCancelled, service.OutcomeCancelled}, outcomes)
			})
		})
	}
}

// TestExecutionServiceRunGroupConflictMessage checks a group error, which the parser
// returns with the feature, fails the run with the parser's text, before anything runs,
// and only once every file is read.
func TestExecutionServiceRunGroupConflictMessage(t *testing.T) {
	a, b := service.Source{Path: "a.feature"}, service.Source{Path: "b.feature"}
	errConflict := errors.New("group: scenario is in two groups: a.feature:4: @sauron_group_a and @sauron_group_b")
	errSyntax := errors.New("parser: b.feature: (3:5): expected: #EOF")
	feature := func(src service.Source) service.Feature {
		return service.Feature{Source: src, Pickles: []*messages.Pickle{{Name: "y"}}}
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
				p.On("Parse", mock.Anything, b).Return(service.Feature{}, errSyntax).Once()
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
			got, err := newServiceOf(parser, discovery, exec, 4).Run(t.Context(), service.ExecutionPlan{Path: "smoke"})

			// Assert
			discovery.AssertExpectations(t)
			parser.AssertExpectations(t)
			exec.AssertNotCalled(t, "Run", mock.Anything, mock.Anything)
			assert.Nil(t, got)
			require.ErrorIs(t, err, tt.wantErr)
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

// TestExecutionServiceRunReturnsPartialResult runs an ungrouped suite and a group: a suite
// that fails still leaves what ran in the result, which comes with the run's error, and
// the plan's monitor is told of the run's start and of its end with that error.
func TestExecutionServiceRunReturnsPartialResult(t *testing.T) {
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
			monitor, events := recordEvents()

			// Act
			got, err := newService(exec, 2).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "smoke"), Monitor: monitor})

			// Assert
			exec.AssertExpectations(t)
			require.NotNil(t, got, "what ran is returned, error or not")
			assert.Equal(t, tt.wantFeatures, featuresOf(dir, got.Results))
			seen := events()
			require.NotEmpty(t, seen)
			started, ok := seen[0].(service.RunStarted)
			require.True(t, ok, "the first event is RunStarted")
			planned := make([]string, 0, len(started.Scenarios))
			for _, p := range started.Scenarios {
				planned = append(planned, p.Scenario.Name+" in group "+p.Group)
			}
			assert.Equal(t, []string{"one in group ", "two in group g"}, planned, "every scenario, by feature file, in the order written")
			assert.Equal(t, started.Scenarios, got.Planned, "the result plans what RunStarted did")
			finished, ok := seen[len(seen)-1].(service.RunFinished)
			require.True(t, ok, "the last event is RunFinished")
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

// drainingSteps binds "drain", which closes drain the first time, then lets the run's other
// goroutines see it before the step ends, "drain once a scenario waits", which does so once
// waited is closed, or after a minute when no scenario waits, and "still runs", a step after
// them.
func drainingSteps(drain chan struct{}, waited <-chan struct{}) service.ScenarioInitializer {
	var once sync.Once
	closeDrain := func() error {
		once.Do(func() { close(drain) })
		time.Sleep(time.Second)
		return nil
	}
	return func(_ service.FeatureDir, _ service.FactsReporter, sc *godog.ScenarioContext) {
		sc.Step(`^drain$`, closeDrain)
		sc.Step(`^drain once a scenario waits$`, func() error {
			select {
			case <-waited:
			case <-time.After(time.Minute):
			}
			return closeDrain()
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
		case service.ScenarioWaiting:
			if filepath.Base(e.Scenario.Source.Path) == file {
				got = append(got, "waiting "+e.Scenario.Name)
			}
		case service.ScenarioStarted:
			if filepath.Base(e.Scenario.Source.Path) == file {
				got = append(got, "started "+e.Scenario.Name)
			}
		case service.ScenarioFinished:
			if filepath.Base(e.Result.Scenario.Source.Path) == file {
				got = append(got, fmt.Sprintf("finished %s %s%s", e.Result.Scenario.Name, e.Result.Outcome, reasonNames[e.Result.Reason]))
			}
		}
	}
	return got
}

// signalFirstWait passes every event on to monitor; waited is closed once monitor got the
// first ScenarioWaiting.
func signalFirstWait(monitor service.Monitor) (_ service.Monitor, waited <-chan struct{}) {
	first := make(chan struct{})
	var once sync.Once
	return service.MonitorFunc(func(e service.Event) {
		monitor.Notify(e)
		if _, waiting := e.(service.ScenarioWaiting); waiting {
			once.Do(func() { close(first) })
		}
	}), first
}

func countDraining(events []service.Event) int {
	n := 0
	for _, e := range events {
		if _, ok := e.(service.RunDraining); ok {
			n++
		}
	}
	return n
}

// TestExecutionServiceDrain closes the drain from the first scenario's step, in a bubble. The
// groups are admitted first, by name, then the ungrouped suite; the suite that runs drains
// only once the queued one was announced.
func TestExecutionServiceDrain(t *testing.T) {
	const (
		drained = "Feature: x\n  Scenario: y\n    Given drain\n"
		// drainedOnceWaiting drains once the other suite's scenario was announced as waiting.
		drainedOnceWaiting = "Feature: x\n  Scenario: y\n    Given drain once a scenario waits\n"
		three              = "Feature: x\n  Scenario: one\n    Given drain\n    And still runs\n  Scenario: two\n    Given drain\n  Scenario: three\n    Given drain\n"
	)
	var (
		passed  = func(name string) outcomeOf { return outcomeOf{name: name, outcome: service.OutcomePassed} }
		skipped = func(name string) outcomeOf {
			return outcomeOf{name: name, outcome: service.OutcomeSkipped, reason: service.OutcomeReasonDrained}
		}
	)
	tests := []struct {
		name  string
		limit int
		files map[string]string
		want  []outcomeOf
		// wantEvents are the scenario events of each feature file named.
		wantEvents map[string][]string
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
			name:  "a group waiting for its permit is skipped",
			limit: 1,
			files: map[string]string{"smoke/a.feature": "@sauron_group_g\n" + drainedOnceWaiting, "smoke/b.feature": "@sauron_group_h\n" + drained},
			want:  []outcomeOf{passed("y"), skipped("y")},
			wantEvents: map[string][]string{
				"a.feature": {"started y", "finished y PASSED"},
				"b.feature": {"waiting y", "finished y SKIPPED DRAINED"},
			},
		},
		{
			name:  "the queued ungrouped suite is skipped while a group drains",
			limit: 1,
			files: map[string]string{"smoke/a.feature": drained, "smoke/b.feature": "@sauron_group_h\n" + drainedOnceWaiting},
			want:  []outcomeOf{passed("y"), skipped("y")},
			wantEvents: map[string][]string{
				"a.feature": {"waiting y", "finished y SKIPPED DRAINED"},
				"b.feature": {"started y", "finished y PASSED"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				collections := writeFiles(t, tt.files)
				drain := make(chan struct{})
				recorder, events := recordEvents()
				monitor, waited := signalFirstWait(recorder)

				// Act
				got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, drainingSteps(drain, waited)), tt.limit).
					Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke"), Monitor: monitor, Drain: drain})

				// Assert
				require.NoError(t, err)
				assert.ElementsMatch(t, tt.want, outcomesOf(got.Results))
				assert.Equal(t, 1, countDraining(events()), "RunDraining once")
				for file, want := range tt.wantEvents {
					assert.Equal(t, want, scenarioEventsOf(events(), file), file)
				}
			})
		})
	}
}

// TestExecutionServiceDrainThenCancel drains the run, then cancels it a minute later: the
// running step, which would wait an hour, ends at the cancel, not at the drain, and its scenario
// is cancelled. A scenario
// that had not started at the drain stays Skipped with reason Drained after the cancel.
func TestExecutionServiceDrainThenCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		collections := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given drain and wait\n  Scenario: two\n    Given drain and wait\n"})
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		drain := make(chan struct{})
		var interruptedAfter time.Duration
		initializer := func(_ service.FeatureDir, _ service.FactsReporter, sc *godog.ScenarioContext) {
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
		monitor, events := recordEvents()

		// Act
		got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, initializer), 1).
			Run(ctx, service.ExecutionPlan{Path: filepath.Join(collections, "smoke"), Monitor: monitor, Drain: drain})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, time.Minute, interruptedAfter, "the step ends at the cancel")
		require.Len(t, byFeature(got.Results), 1)
		require.Len(t, got.Results, 2)
		result := got.Results[0]
		assert.Equal(t, service.OutcomeCancelled, result.Outcome)
		assert.ErrorIs(t, result.Err, context.Canceled)
		assert.Equal(t, []outcomeOf{
			{name: "one", outcome: service.OutcomeCancelled},
			{name: "two", outcome: service.OutcomeSkipped, reason: service.OutcomeReasonDrained},
		}, outcomesOf(got.Results), "the scenario not started at the drain stays Drained after the cancel")
		assert.Equal(t, 1, countDraining(events()), "RunDraining once")
	})
}

// TestExecutionServiceNilDrain runs in a bubble, so the watcher of a drain that never
// comes must still exit with the run.
func TestExecutionServiceNilDrain(t *testing.T) {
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
				monitor, events := recordEvents()

				// Act
				got, err := newService(newSuiteRunner(zap.NewNop(), noopTracer, drainingSteps(make(chan struct{}), nil)), 1).
					Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(collections, "smoke"), Monitor: monitor, Drain: tt.drain})

				// Assert
				require.NoError(t, err)
				assert.Equal(t, []outcomeOf{
					{name: "one", outcome: service.OutcomePassed},
					{name: "two", outcome: service.OutcomePassed},
				}, outcomesOf(got.Results))
				assert.Zero(t, countDraining(events()))
			})
		})
	}
}
