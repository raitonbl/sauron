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
	return newServiceOf(localFiles{}, localFiles{}, runner, n)
}

func newServiceOf(parser service.FeatureParser, discovery service.DiscoveryService, runner suiteRunner, n int) service.ExecutionService {
	cfg := config.Configuration{Execution: config.Execution{Concurrency: n, ScenarioTimeout: 30 * time.Minute}}
	return newExecutionService(parser, discovery, runner, cfg)
}

// wantSuite is what a suite runs: by feature file, under the test's folder, its
// scenarios' names, at what concurrency, with which tag filter, and whether each
// scenario takes a permit of its own (the ungrouped suite) or the suite holds one (a group).
type wantSuite struct {
	scenarios   map[string][]string
	tags        string
	concurrency int
	perScenario bool
}

// suiteFor matches the suite want describes, of the run's folder and the timeout, with
// or without logs.
func suiteFor(dir string, logs bool, want wantSuite) any {
	return mock.MatchedBy(func(s suite) bool {
		_, discarded := s.Logs.(discardLogs)
		_, perScenario := s.Permits.(*permitPerScenario)
		scenarios := map[string][]string{}
		for _, f := range s.Features {
			path, _ := filepath.Rel(dir, f.Source.Path)
			for _, p := range f.Pickles {
				scenarios[filepath.ToSlash(path)] = append(scenarios[filepath.ToSlash(path)], p.Name)
			}
		}
		return s.Root != "" && discarded == !logs && s.Timeout == 30*time.Minute &&
			s.Tags == want.tags && s.Concurrency == want.concurrency && perScenario == want.perScenario &&
			reflect.DeepEqual(scenarios, want.scenarios)
	})
}

// each reports every scenario of the suite with outcome.
func each(outcome service.Outcome) func(suite) *report {
	return func(s suite) *report {
		r := &report{}
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				r.Scenarios = append(r.Scenarios, service.ScenarioResult{Scenario: service.Scenario{Source: f.Source, Pickle: p}, Outcome: outcome})
			}
		}
		return r
	}
}

// wantFeature is a feature file's result: its source, under the test's folder, and its
// scenarios' names and outcomes, in order.
type wantFeature struct {
	source    service.Source
	scenarios []string
	outcomes  []service.Outcome
}

func featuresOf(dir string, results []service.FeatureResult) []wantFeature {
	got := make([]wantFeature, 0, len(results))
	for _, r := range results {
		source := r.Source
		source.Path, _ = filepath.Rel(dir, source.Path)
		source.Path = filepath.ToSlash(source.Path)
		f := wantFeature{source: source}
		for _, s := range r.Scenarios {
			if s.Scenario.Source != r.Source {
				f.scenarios = append(f.scenarios, "from another file: "+s.Scenario.Name)
				continue
			}
			f.scenarios = append(f.scenarios, s.Scenario.Name)
			f.outcomes = append(f.outcomes, s.Outcome)
		}
		got = append(got, f)
	}
	return got
}

func TestExecutionServiceRun(t *testing.T) {
	files := map[string]string{
		"books/smoke/b.feature":        minimal,
		"books/smoke/a.feature":        minimal,
		"books/smoke/team-a/c.feature": minimal,
		"single/deploy.feature":        minimal,
		"books/broken/a.feature":       minimal,
		"books/broken/b.feature":       broken,
		"single/two.feature":           "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
		"groups/a.feature":             "Feature: x\n  @sauron_group_g\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
		"groups/b.feature":             "@sauron_group_g\nFeature: x\n  Scenario: three\n    Given c\n",
		"groups/c.feature":             "@sauron_group_h\nFeature: x\n  Scenario: four\n    Given d\n",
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
			name: "runs the feature files of a book as one suite, with logs under the log directory",
			plan: service.ExecutionPlan{Path: "books/smoke", LogDir: "out"},
			setup: func(exec *MockBasedSuiteRunner, dir string) {
				exec.On("Run", mock.Anything, suiteFor(dir, true, wantSuite{
					scenarios:   map[string][]string{"books/smoke/a.feature": {"y"}, "books/smoke/b.feature": {"y"}},
					concurrency: 4, perScenario: true,
				})).Return(each(service.OutcomePassed), nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: service.Source{Path: "books/smoke/a.feature", Book: "smoke"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}},
				{source: service.Source{Path: "books/smoke/b.feature", Book: "smoke"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}},
			},
		},
		{
			name: "a feature file given directly, without a log directory: logs are discarded",
			plan: service.ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedSuiteRunner, dir string) {
				exec.On("Run", mock.Anything, suiteFor(dir, false, wantSuite{
					scenarios:   map[string][]string{"single/deploy.feature": {"y"}},
					concurrency: 4, perScenario: true,
				})).Return(each(service.OutcomePassed), nil).Once()
			},
			wantFeatures: []wantFeature{{source: service.Source{Path: "single/deploy.feature"}, scenarios: []string{"y"}, outcomes: []service.Outcome{service.OutcomePassed}}},
		},
		{
			name: "each group is a suite of its own, at concurrency 1, beside the ungrouped suite; results by file in the order written",
			plan: service.ExecutionPlan{Path: "groups"},
			setup: func(exec *MockBasedSuiteRunner, dir string) {
				exec.On("Run", mock.Anything, suiteFor(dir, false, wantSuite{
					scenarios:   map[string][]string{"groups/a.feature": {"two"}},
					tags:        "~@sauron_group_g&&~@sauron_group_h",
					concurrency: 4, perScenario: true,
				})).Return(each(service.OutcomePassed), nil).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, false, wantSuite{
					scenarios:   map[string][]string{"groups/a.feature": {"one"}, "groups/b.feature": {"three"}},
					tags:        "@sauron_group_g",
					concurrency: 1,
				})).Return(each(service.OutcomeFailed), nil).Once()
				exec.On("Run", mock.Anything, suiteFor(dir, false, wantSuite{
					scenarios:   map[string][]string{"groups/c.feature": {"four"}},
					tags:        "@sauron_group_h",
					concurrency: 1,
				})).Return(each(service.OutcomeSkipped), nil).Once()
			},
			wantFeatures: []wantFeature{
				{source: service.Source{Path: "groups/a.feature", Book: "groups"}, scenarios: []string{"one", "two"}, outcomes: []service.Outcome{service.OutcomeFailed, service.OutcomePassed}},
				{source: service.Source{Path: "groups/b.feature", Book: "groups"}, scenarios: []string{"three"}, outcomes: []service.Outcome{service.OutcomeFailed}},
				{source: service.Source{Path: "groups/c.feature", Book: "groups"}, scenarios: []string{"four"}, outcomes: []service.Outcome{service.OutcomeSkipped}},
			},
		},
		{
			name:    "a missing path runs nothing",
			plan:    service.ExecutionPlan{Path: "absent"},
			wantErr: fs.ErrNotExist,
		},
		{
			name:    "a broken feature file runs nothing",
			plan:    service.ExecutionPlan{Path: "books/broken"},
			wantMsg: "execution: parser: books/broken/b.feature",
		},
		{
			name: "a suite runner error fails the run",
			plan: service.ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedSuiteRunner, _ string) {
				exec.On("Run", mock.Anything, mock.Anything).Return(nil, errBoom).Once()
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
			assert.Equal(t, tt.wantFeatures, featuresOf(dir, got.Features))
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
			Return(each(service.OutcomePassed), nil).Once()

		// Act
		_, err := newService(exec, 1).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "a.feature")})

		// Assert
		require.ErrorContains(t, err, "execution: remove run dir")
		exec.AssertExpectations(t)
	})
}

// TestExecutionServiceRunsSuitesAtOnce checks the ungrouped suite and a group run at the
// same time, whatever the limit: each suite waits until the other has started.
func TestExecutionServiceRunsSuitesAtOnce(t *testing.T) {
	// Arrange
	dir := writeFiles(t, map[string]string{"smoke/a.feature": minimal, "smoke/b.feature": "@sauron_group_g\n" + minimal})
	var started sync.WaitGroup
	started.Add(2)
	both := make(chan struct{})
	go func() { started.Wait(); close(both) }()
	exec := &MockBasedSuiteRunner{}
	exec.On("Run", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
		started.Done()
		select {
		case <-both:
		case <-time.After(5 * time.Second):
			t.Error("the suites did not run at the same time")
		}
	}).Return(&report{}, nil).Twice()

	// Act
	got, err := newService(exec, 1).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(dir, "smoke")})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 2)
	exec.AssertExpectations(t)
}

// TestExecutionServiceRunsGodogInParallel runs the ungrouped suite and a group at once, on
// the real executor: run with -race, it guards that godog shares no state between them.
// Each scenario's folder is in its own feature file's folder, in the run's folder.
func TestExecutionServiceRunsGodogInParallel(t *testing.T) {
	// Arrange
	feature := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	books := writeFiles(t, map[string]string{"smoke/a.feature": feature, "smoke/b.feature": feature, "smoke/c.feature": "@sauron_group_g\n" + feature})
	var (
		mu   sync.Mutex
		dirs = map[string]map[string]bool{}
	)
	initializer := func(dir service.FeatureDir, sc *godog.ScenarioContext) {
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
	got, err := newService(newSuiteRunner(zap.NewNop(), initializer), 3).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(books, "smoke"), LogDir: filepath.Join(books, "out")})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 3)
	require.Len(t, dirs, 3)
	for path, folders := range dirs {
		require.Len(t, folders, 1, "the scenarios of %s share its folder", path)
		for dir := range folders {
			assert.True(t, strings.HasPrefix(filepath.Base(dir), featureName(path)+"-"), "%s is named after %s", dir, path)
			assert.True(t, strings.HasPrefix(filepath.Base(filepath.Dir(dir)), "sauron-"), "%s is in the run's folder", dir)
			assert.NoDirExists(t, filepath.Dir(dir), "the run's folder is removed after it")
		}
	}
	for _, f := range got.Features {
		names := make([]string, 0, len(f.Scenarios))
		for _, s := range f.Scenarios {
			assert.Equal(t, f.Source, s.Scenario.Source)
			assert.ErrorIs(t, s.Err, service.ErrNotImplemented)
			names = append(names, s.Scenario.Name)
		}
		assert.Equal(t, []string{"one", "two", "three"}, names, "the scenarios of %s, in the order written", f.Source.Path)
	}
}

// probe is an initializer for the tests run in a bubble: each scenario, once it has its
// permit, calls during with its feature file's name and its own, then sleeps for as long as
// sleep says, the later in the file the shorter by default, so with room the later ones
// finish first.
type probe struct {
	mu     sync.Mutex
	during func(file, scenario string, start bool)
	sleep  func(file, scenario string, line int64) time.Duration
}

func (p *probe) initialize(_ service.FeatureDir, sc *godog.ScenarioContext) {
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

func namesOf(features []service.FeatureResult) [][]string {
	names := make([][]string, 0, len(features))
	for _, f := range features {
		var feature []string
		for _, s := range f.Scenarios {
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
				books := writeFiles(t, tt.files)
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
				got, err := newService(newSuiteRunner(zap.NewNop(), p.initialize), tt.limit).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(books, "smoke")})

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantPeak, peak)
				assert.Equal(t, tt.wantNames, namesOf(got.Features))
			})
		})
	}
}

// TestExecutionServiceRunsAGroupInOrder runs a group spread over two feature files, the
// earlier scenarios the longer: they still run one at a time, in the order written.
func TestExecutionServiceRunsAGroupInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		books := writeFiles(t, map[string]string{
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
		_, err := newService(newSuiteRunner(zap.NewNop(), p.initialize), 4).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(books, "smoke")})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []string{"a:one true", "a:one false", "a:two true", "a:two false", "b:three true", "b:three false"}, events)
	})
}

// groupWatch counts, for TestExecutionServiceGroupLeavesRoom, the ungrouped scenarios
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

// TestExecutionServiceGroupLeavesRoom runs, in a bubble at a limit of 2, a group whose one
// scenario takes 25s beside six ungrouped scenarios of 10s each: while the group runs, the
// ungrouped scenarios run one at a time, and two at once after it ends.
func TestExecutionServiceGroupLeavesRoom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		six := "Feature: x\n  Scenario: u1\n    Given a\n  Scenario: u2\n    Given a\n  Scenario: u3\n    Given a\n" +
			"  Scenario: u4\n    Given a\n  Scenario: u5\n    Given a\n  Scenario: u6\n    Given a\n"
		books := writeFiles(t, map[string]string{"smoke/g.feature": "@sauron_group_g\nFeature: x\n  Scenario: long\n    Given a\n", "smoke/u.feature": six})
		w := &groupWatch{}
		p := &probe{during: w.see, sleep: func(file, _ string, _ int64) time.Duration {
			if file == "g" {
				return 25 * time.Second
			}
			return 10 * time.Second
		}}

		// Act
		_, err := newService(newSuiteRunner(zap.NewNop(), p.initialize), 2).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(books, "smoke")})

		// Assert
		require.NoError(t, err)
		assert.Equal(t, 1, w.during, "one ungrouped scenario at a time while the group runs")
		assert.Equal(t, 2, w.afterGroup, "two once the group ended")
	})
}

// TestExecutionServiceGroupHoldsItsPermit runs, in a bubble at a limit of 1, a group of two
// scenarios beside an ungrouped one, which never runs between the group's two.
func TestExecutionServiceGroupHoldsItsPermit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		books := writeFiles(t, map[string]string{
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
		_, err := newService(newSuiteRunner(zap.NewNop(), p.initialize), 1).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(books, "smoke")})

		// Assert
		require.NoError(t, err)
		assert.Len(t, started, 3)
		assert.Contains(t, [][]string{{"g1", "g2", "u1"}, {"u1", "g1", "g2"}}, started, "the group's scenarios run one after the other")
	})
}

func TestExecutionServiceRunFailsOnlyTheFeatureOfAFailingScenario(t *testing.T) {
	// Arrange
	books := writeFiles(t, map[string]string{
		"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given ok\n  Scenario: two\n    Given fail\n",
		"smoke/b.feature": "Feature: x\n  Scenario: three\n    Given ok\n",
	})
	initializer := func(_ service.FeatureDir, sc *godog.ScenarioContext) {
		sc.Step(`^ok$`, func() error { return nil })
		sc.Step(`^fail$`, func() error { return errBoom })
	}

	// Act
	got, err := newService(newSuiteRunner(zap.NewNop(), initializer), 2).Run(t.Context(), service.ExecutionPlan{Path: filepath.Join(books, "smoke")})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 2)
	assert.False(t, got.Features[0].Passed())
	assert.Equal(t, []service.Outcome{service.OutcomePassed, service.OutcomeFailed}, []service.Outcome{got.Features[0].Scenarios[0].Outcome, got.Features[0].Scenarios[1].Outcome})
	assert.True(t, got.Features[1].Passed())
	assert.False(t, got.Passed())
}

// TestExecutionServiceRunCancelled cancels the run during the first scenario, with room
// for one at a time: the scenarios still queued are skipped, without a hook run.
func TestExecutionServiceRunCancelled(t *testing.T) {
	// Arrange
	books := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	logs, hooks := &MockBasedLogs{}, &servicemock.MockBasedScenarioInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	allow(logs, hooks)

	// Act
	got, err := newService(newSuiteRunner(zap.NewNop(), hooks.Initialize), 1).Run(ctx, service.ExecutionPlan{Path: filepath.Join(books, "smoke")})

	// Assert
	require.NoError(t, err)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "three")
	require.Len(t, got.Features, 1)
	outcomes := make([]service.Outcome, 0, 3)
	for _, s := range got.Features[0].Scenarios {
		outcomes = append(outcomes, s.Outcome)
	}
	assert.Equal(t, []service.Outcome{service.OutcomeErrored, service.OutcomeSkipped, service.OutcomeSkipped}, outcomes)
}

// TestExecutionServiceRunCancelledWhileWaiting runs two suites with room for one scenario:
// whichever scenario starts first cancels the run, and the other, waiting for the permit,
// is skipped.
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
				books := writeFiles(t, tt.files)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				initializer := func(_ service.FeatureDir, sc *godog.ScenarioContext) {
					sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
						cancel()
						return ctx, nil
					})
				}

				// Act
				got, err := newService(newSuiteRunner(zap.NewNop(), initializer), 1).Run(ctx, service.ExecutionPlan{Path: filepath.Join(books, "smoke")})

				// Assert
				require.NoError(t, err)
				outcomes := make([]service.Outcome, 0, 2)
				for _, f := range got.Features {
					for _, s := range f.Scenarios {
						outcomes = append(outcomes, s.Outcome)
					}
				}
				assert.ElementsMatch(t, []service.Outcome{service.OutcomeErrored, service.OutcomeSkipped}, outcomes)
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
