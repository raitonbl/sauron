package service

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration"
)

const (
	minimal = "Feature: x\n  Scenario: y\n    Given a\n"
	broken  = "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"
)

// newPool returns a pool of size that stops with the test.
func newPool(t *testing.T, size int) pond.Pool {
	t.Helper()
	p := pond.NewPool(size)
	t.Cleanup(p.StopAndWait)
	return p
}

// batchFor matches the batch of the scenario named scenario of the feature file at path
// under dir, with or without logs.
func batchFor(dir, path, scenario string, logs bool) any {
	return mock.MatchedBy(func(b batch) bool {
		_, discarded := b.Logs.(discardLogs)
		return b.Feature.Source.Path == filepath.Join(dir, path) && b.Root != "" && discarded == !logs && b.Timeout == 30*time.Minute &&
			len(b.Feature.Pickles) == 1 && b.Feature.Pickles[0].Name == scenario
	})
}

// reportOf is the report of one scenario with outcome.
func reportOf(outcome Outcome) *report {
	return &report{Scenarios: []ScenarioResult{{Outcome: outcome}}}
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
	}
	passed, failed := reportOf(OutcomePassed), reportOf(OutcomeFailed)
	tests := []struct {
		name         string
		plan         ExecutionPlan
		setup        func(exec *MockBasedExecutor, dir string)
		wantFeatures []FeatureResult
		wantErr      error
		wantMsg      string
	}{
		{
			name: "runs each feature file of a book as a batch of its own, with logs under the log directory",
			plan: ExecutionPlan{Path: "books/smoke", LogDir: "out"},
			setup: func(exec *MockBasedExecutor, dir string) {
				exec.On("Execute", mock.Anything, batchFor(dir, "books/smoke/a.feature", "y", true)).Return(passed, nil).Once()
				exec.On("Execute", mock.Anything, batchFor(dir, "books/smoke/b.feature", "y", true)).Return(passed, nil).Once()
			},
			wantFeatures: []FeatureResult{
				{Source: Source{Path: "books/smoke/a.feature", Book: "smoke"}, Scenarios: passed.Scenarios},
				{Source: Source{Path: "books/smoke/b.feature", Book: "smoke"}, Scenarios: passed.Scenarios},
			},
		},
		{
			name: "a feature file given directly, without a log directory: logs are discarded",
			plan: ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedExecutor, dir string) {
				exec.On("Execute", mock.Anything, batchFor(dir, "single/deploy.feature", "y", false)).Return(passed, nil).Once()
			},
			wantFeatures: []FeatureResult{{Source: Source{Path: "single/deploy.feature"}, Scenarios: passed.Scenarios}},
		},
		{
			name: "runs each scenario as a batch of its own, its results in the order written",
			plan: ExecutionPlan{Path: "single/two.feature"},
			setup: func(exec *MockBasedExecutor, dir string) {
				exec.On("Execute", mock.Anything, batchFor(dir, "single/two.feature", "one", false)).Return(failed, nil).Once()
				exec.On("Execute", mock.Anything, batchFor(dir, "single/two.feature", "two", false)).Return(passed, nil).Once()
			},
			wantFeatures: []FeatureResult{{Source: Source{Path: "single/two.feature"}, Scenarios: append(slices.Clone(failed.Scenarios), passed.Scenarios...)}},
		},
		{
			name:    "a missing path runs nothing",
			plan:    ExecutionPlan{Path: "absent"},
			wantErr: fs.ErrNotExist,
		},
		{
			name:    "a broken feature file runs nothing",
			plan:    ExecutionPlan{Path: "books/broken"},
			wantMsg: "execution: parser: books/broken/b.feature",
		},
		{
			name: "an executor error fails the run",
			plan: ExecutionPlan{Path: "single/deploy.feature"},
			setup: func(exec *MockBasedExecutor, _ string) {
				exec.On("Execute", mock.Anything, mock.Anything).Return(nil, errBoom).Once()
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, files)
			exec := &MockBasedExecutor{}
			if tt.setup != nil {
				tt.setup(exec, dir)
			}
			cfg := config.Configuration{Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
			svc := newExecutionService(NewParser(noop.NewTracerProvider().Tracer("")), newDiscoveryService(noop.NewTracerProvider().Tracer("")), exec, newPool(t, 4), cfg)
			plan := tt.plan
			plan.Path = filepath.Join(dir, plan.Path)

			// Act
			got, err := svc.Run(t.Context(), plan)

			// Assert
			exec.AssertExpectations(t)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			if tt.wantMsg != "" {
				require.Error(t, err)
				assert.Contains(t, strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), ""), tt.wantMsg)
				return
			}
			require.NoError(t, err)
			for i := range tt.wantFeatures {
				tt.wantFeatures[i].Source.Path = filepath.Join(dir, tt.wantFeatures[i].Source.Path)
			}
			assert.Equal(t, tt.wantFeatures, got.Features)
		})
	}
}

func TestExecutionServiceRunDir(t *testing.T) {
	newService := func(t *testing.T, exec *MockBasedExecutor) ExecutionService {
		cfg := config.Configuration{Execution: config.Execution{ScenarioTimeout: 30 * time.Minute}}
		return newExecutionService(NewParser(noop.NewTracerProvider().Tracer("")), newDiscoveryService(noop.NewTracerProvider().Tracer("")), exec, newPool(t, 1), cfg)
	}

	t.Run("a run folder that cannot be made runs nothing", func(t *testing.T) {
		// Arrange
		dir := writeFiles(t, map[string]string{"a.feature": minimal})
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
		exec := &MockBasedExecutor{}

		// Act
		_, err := newService(t, exec).Run(t.Context(), ExecutionPlan{Path: filepath.Join(dir, "a.feature")})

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
		exec := &MockBasedExecutor{}
		exec.On("Execute", mock.Anything, mock.Anything).
			Run(func(args mock.Arguments) { locked, _ = lock(args.Get(1).(batch).Root) }).
			Return(reportOf(OutcomePassed), nil).Once()

		// Act
		_, err := newService(t, exec).Run(t.Context(), ExecutionPlan{Path: filepath.Join(dir, "a.feature")})

		// Assert
		require.ErrorContains(t, err, "execution: remove run dir")
		exec.AssertExpectations(t)
	})
}

// TestExecutionServiceRunInParallel checks the feature files of a book run at once, up
// to the pool's size: each batch waits until the other has started.
func TestExecutionServiceRunInParallel(t *testing.T) {
	// Arrange
	dir := writeFiles(t, map[string]string{"smoke/a.feature": minimal, "smoke/b.feature": minimal})
	var started sync.WaitGroup
	started.Add(2)
	both := make(chan struct{})
	go func() { started.Wait(); close(both) }()
	exec := &MockBasedExecutor{}
	exec.On("Execute", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
		started.Done()
		select {
		case <-both:
		case <-time.After(5 * time.Second):
			t.Error("the batches did not run at the same time")
		}
	}).Return(&report{}, nil).Twice()
	svc := newExecutionService(NewParser(noop.NewTracerProvider().Tracer("")), newDiscoveryService(noop.NewTracerProvider().Tracer("")), exec, newPool(t, 2), config.Configuration{})

	// Act
	got, err := svc.Run(t.Context(), ExecutionPlan{Path: filepath.Join(dir, "smoke")})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 2)
	exec.AssertExpectations(t)
}

// TestExecutionServiceRunsGodogInParallel runs the scenarios of three feature files at
// once, on the real executor: run with -race, it guards that godog shares no state
// between them.
func TestExecutionServiceRunsGodogInParallel(t *testing.T) {
	// Arrange
	feature := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	books := writeFiles(t, map[string]string{"smoke/a.feature": feature, "smoke/b.feature": feature, "smoke/c.feature": feature})
	var (
		mu   sync.Mutex
		dirs = map[string]string{}
	)
	// Each scenario sees a folder of its own, named after its feature file, which exists while it runs.
	initializer := func(f integration.Feature, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			mu.Lock()
			defer mu.Unlock()
			assert.DirExists(t, f.Dir)
			assert.True(t, strings.HasPrefix(filepath.Base(f.Dir), featureName(f.Path)+"-"), "%s is named after %s", f.Dir, f.Path)
			dirs[f.Dir] = f.Path + ":" + p.Name
			return ctx, nil
		})
	}
	svc := newExecutionService(NewParser(noop.NewTracerProvider().Tracer("")), newDiscoveryService(noop.NewTracerProvider().Tracer("")), newExecutor(zap.NewNop(), initializer), newPool(t, 3), config.Configuration{})

	// Act
	got, err := svc.Run(t.Context(), ExecutionPlan{Path: filepath.Join(books, "smoke"), LogDir: filepath.Join(books, "out")})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 3)
	require.Len(t, dirs, 9, "one folder per scenario")
	for dir := range dirs {
		assert.True(t, strings.HasPrefix(filepath.Base(filepath.Dir(dir)), "sauron-"), "%s is in the run's folder", dir)
		assert.NoDirExists(t, dir, "the scenario's batch folder is removed after it")
		assert.NoDirExists(t, filepath.Dir(dir), "the run's folder is removed after it")
	}
	for _, f := range got.Features {
		names := make([]string, 0, len(f.Scenarios))
		for _, s := range f.Scenarios {
			assert.Equal(t, f.Source, s.Scenario.Source)
			assert.ErrorIs(t, s.Err, ErrNotImplemented)
			names = append(names, s.Scenario.Name)
		}
		assert.Equal(t, []string{"one", "two", "three"}, names, "the scenarios of %s, in the order written", f.Source.Path)
	}
}

// TestExecutionServiceRunsScenariosOnThePool runs in a bubble: each scenario sleeps
// longer the earlier it is written, so with room on the pool the later ones finish first.
// The pool is not stopped: pond stops a pool through its default pool, which is outside
// the bubble; its idle workers exit on their own.
func TestExecutionServiceRunsScenariosOnThePool(t *testing.T) {
	three := "Feature: x\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n  Scenario: three\n    Given c\n"
	tests := []struct {
		name      string
		limit     int
		files     map[string]string
		wantPeak  int
		wantNames [][]string
	}{
		{
			name:      "the scenarios of a feature file run at once, up to the limit",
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
			name:      "a feature file tagged @serial runs one scenario at a time",
			limit:     2,
			files:     map[string]string{"smoke/a.feature": "@serial\n" + three},
			wantPeak:  1,
			wantNames: [][]string{{"one", "two", "three"}},
		},
		{
			name:      "a @serial feature file runs beside the others",
			limit:     4,
			files:     map[string]string{"smoke/a.feature": "@serial\n" + three, "smoke/b.feature": three},
			wantPeak:  4,
			wantNames: [][]string{{"one", "two", "three"}, {"one", "two", "three"}},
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
				var (
					mu            sync.Mutex
					running, peak int
				)
				initializer := func(_ integration.Feature, sc *godog.ScenarioContext) {
					sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
						mu.Lock()
						running++
						peak = max(peak, running)
						mu.Unlock()
						time.Sleep(time.Duration(10-p.Location.Line) * time.Second)
						mu.Lock()
						running--
						mu.Unlock()
						return ctx, nil
					})
				}
				svc := newExecutionService(NewParser(noop.NewTracerProvider().Tracer("")), newDiscoveryService(noop.NewTracerProvider().Tracer("")), newExecutor(zap.NewNop(), initializer), pond.NewPool(tt.limit), config.Configuration{})

				// Act
				got, err := svc.Run(t.Context(), ExecutionPlan{Path: filepath.Join(books, "smoke")})

				// Assert
				require.NoError(t, err)
				assert.Equal(t, tt.wantPeak, peak)
				names := make([][]string, 0, len(got.Features))
				for _, f := range got.Features {
					var feature []string
					for _, s := range f.Scenarios {
						feature = append(feature, s.Scenario.Name)
					}
					names = append(names, feature)
				}
				assert.Equal(t, tt.wantNames, names)
			})
		})
	}
}

func TestExecutionServiceRunFailsOnlyTheFeatureOfAFailingScenario(t *testing.T) {
	// Arrange
	books := writeFiles(t, map[string]string{
		"smoke/a.feature": "Feature: x\n  Scenario: one\n    Given ok\n  Scenario: two\n    Given fail\n",
		"smoke/b.feature": "Feature: x\n  Scenario: three\n    Given ok\n",
	})
	initializer := func(_ integration.Feature, sc *godog.ScenarioContext) {
		sc.Step(`^ok$`, func() error { return nil })
		sc.Step(`^fail$`, func() error { return errBoom })
	}
	svc := newExecutionService(NewParser(noop.NewTracerProvider().Tracer("")), newDiscoveryService(noop.NewTracerProvider().Tracer("")), newExecutor(zap.NewNop(), initializer), newPool(t, 2), config.Configuration{})

	// Act
	got, err := svc.Run(t.Context(), ExecutionPlan{Path: filepath.Join(books, "smoke")})

	// Assert
	require.NoError(t, err)
	require.Len(t, got.Features, 2)
	assert.False(t, got.Features[0].Passed())
	assert.Equal(t, []Outcome{OutcomePassed, OutcomeFailed}, []Outcome{got.Features[0].Scenarios[0].Outcome, got.Features[0].Scenarios[1].Outcome})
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
	logs, hooks := &MockBasedLogs{}, &MockBasedInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	allow(logs, hooks)
	svc := newExecutionService(NewParser(noop.NewTracerProvider().Tracer("")), newDiscoveryService(noop.NewTracerProvider().Tracer("")), newExecutor(zap.NewNop(), hooks.Initialize), newPool(t, 1), config.Configuration{})

	// Act
	got, err := svc.Run(ctx, ExecutionPlan{Path: filepath.Join(books, "smoke")})

	// Assert
	require.NoError(t, err)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "three")
	require.Len(t, got.Features, 1)
	outcomes := make([]Outcome, 0, 3)
	for _, s := range got.Features[0].Scenarios {
		outcomes = append(outcomes, s.Outcome)
	}
	assert.Equal(t, []Outcome{OutcomeErrored, OutcomeSkipped, OutcomeSkipped}, outcomes)
}
