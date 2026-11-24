package execution

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/failsafe-go/failsafe-go/bulkhead"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/service/mock"
)

// suiteOf is a suite of features, without logs, a timeout or a monitor that keeps anything,
// that runs one scenario at a time, each taking a permit of its own, admitted for the test.
func suiteOf(t *testing.T, features ...service.Feature) suite {
	t.Helper()
	return suite{
		Features: features, Root: t.TempDir(), Logs: discardLogs{}, Concurrency: 1, Admission: t.Context(),
		Permits: newPermitPerScenario(bulkhead.New[any](1)), Monitor: service.MonitorFunc(func(service.Event) {}),
	}
}

// only keeps of f the scenarios named names.
func only(f service.Feature, names ...string) service.Feature {
	f.Pickles = slices.DeleteFunc(slices.Clone(f.Pickles), func(p *messages.Pickle) bool { return !slices.Contains(names, p.Name) })
	return f
}

// write is one expected write to a log and the error it answers.
type write struct {
	text string
	err  error
}

// newLog returns a log that expects exactly writes, then one Close answering closeErr.
func newLog(t *testing.T, closeErr error, writes ...write) *MockBasedWriteCloser {
	t.Helper()
	log := &MockBasedWriteCloser{}
	for _, w := range writes {
		log.On("Write", []byte(w.text)).Return(len(w.text), w.err).Once()
	}
	log.On("Close").Return(closeErr).Once()
	t.Cleanup(func() { log.AssertExpectations(t) })
	return log
}

// named matches the scenario called name.
func named(name string) any {
	return mock.MatchedBy(func(s service.Scenario) bool { return s.Name == name })
}

// allow lets every hook pass and every log accept anything, for what a case does not
// set itself; expectations set before it take precedence.
func allow(logs *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
	log := &MockBasedWriteCloser{}
	log.On("Write", mock.Anything).Return(0, nil).Maybe()
	log.On("Close").Return(nil).Maybe()
	logs.On("Open", mock.Anything).Return(log, nil).Maybe()
	for _, hook := range []string{"BeforeScenario", "BeforeStep"} {
		hooks.On(hook, mock.Anything, mock.Anything).Return(nil).Maybe()
	}
	for _, hook := range []string{"AfterScenario", "AfterStep"} {
		hooks.On(hook, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	}
}

// hasDeadline matches a ctx that has a deadline, or none when want is false.
func hasDeadline(want bool) func(context.Context) bool {
	return func(ctx context.Context) bool {
		_, ok := ctx.Deadline()
		return ok == want
	}
}

// want is the expected result of one scenario: its name, its outcome, the errors its
// error wraps and the texts it contains.
type want struct {
	name     string
	outcome  service.Outcome
	errs     []error
	contains []string
}

// assert checks one scenario's result against w.
func (w want) assert(t *testing.T, got service.ScenarioResult) {
	t.Helper()
	assert.Equal(t, w.name, got.Scenario.Name)
	assert.Equal(t, w.outcome, got.Outcome, w.name)
	for _, e := range w.errs {
		assert.ErrorIs(t, got.Err, e, w.name)
	}
	for _, c := range w.contains {
		assert.ErrorContains(t, got.Err, c, w.name)
	}
}

func TestSuiteRunnerRun(t *testing.T) {
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n    Then c\n")
	oneStep := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")
	stepless := newFeature(t, "empty.feature", "Feature: a\n  Scenario: empty\n")
	mixed := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: empty\n  Scenario: two\n    Given b\n")
	unrun := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")
	unrun.Pickles = append(unrun.Pickles, unrun.Pickles[0])

	undefinedA := want{name: "one", outcome: service.OutcomeErrored, errs: []error{service.ErrNotImplemented}, contains: []string{`executor: step not implemented: "a"`}}
	afterUndefinedA := func(contains string) []want {
		w := undefinedA
		w.contains = append([]string{contains}, w.contains...)
		return []want{w}
	}
	setupErr := func(contains string) []want {
		return []want{{name: "one", outcome: service.OutcomeErrored, errs: []error{errSetup}, contains: []string{contains}}}
	}
	steplessErr := func(contains string) []want {
		return []want{{name: "empty", outcome: service.OutcomeErrored, errs: []error{errNoSteps, errSetup}, contains: []string{contains}}}
	}

	tests := []struct {
		name    string
		feature service.Feature
		timeout time.Duration
		setup   func(t *testing.T, logs *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer)
		want    []want
		wantMsg string
	}{
		{
			name: "nothing to run",
			want: nil,
		},
		{
			name:    "every undefined step errors its scenario, in the order written",
			feature: a,
			want: []want{
				undefinedA,
				{name: "two", outcome: service.OutcomeErrored, errs: []error{service.ErrNotImplemented}, contains: []string{`executor: step not implemented: "b"`}},
			},
		},
		{
			name:    "logs each step and its status",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, nil, write{text: "step: a\n"}, write{text: "  undefined\n"}), nil).Once()
			},
			want: []want{undefinedA},
		},
		{
			name:    "runs the hooks around the scenario and its step",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
				mock.InOrder(
					hooks.On("BeforeScenario", mock.Anything, "one").Return(nil).Once(),
					hooks.On("BeforeStep", mock.Anything, mock.Anything).Return(nil).Once(),
					hooks.On("AfterStep", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once(),
					hooks.On("AfterScenario", mock.Anything, "one", mock.Anything).Return(nil).Once(),
				)
			},
			want: []want{undefinedA},
		},
		{
			name:    "a before scenario hook fails the scenario",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("BeforeScenario", mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: []want{{name: "one", outcome: service.OutcomeFailed, errs: []error{errHook}}},
		},
		{
			name:    "a before step hook fails the scenario",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("BeforeStep", mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: []want{{name: "one", outcome: service.OutcomeFailed, errs: []error{errHook}}},
		},
		{
			name:    "an after step hook error is kept with the undefined step",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("AfterStep", mock.Anything, mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: afterUndefinedA(errHook.Error()),
		},
		{
			name:    "an after scenario hook error is kept with the undefined step",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("AfterScenario", mock.Anything, mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: afterUndefinedA(errHook.Error()),
		},
		{
			name:    "a log that cannot be opened errors the scenario",
			feature: oneStep,
			setup: func(_ *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("one")).Return(nil, errOpen).Once()
			},
			want: setupErr(errOpen.Error()),
		},
		{
			name:    "a step that cannot be logged errors the scenario",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, nil, write{text: "step: a\n", err: errWrite}, write{text: "  failed\n"}), nil).Once()
			},
			want: setupErr("write log: disk full"),
		},
		{
			name:    "a step status that cannot be logged is kept with the undefined step",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, nil, write{text: "step: a\n"}, write{text: "  undefined\n", err: errWrite}), nil).Once()
			},
			want: afterUndefinedA("write log: disk full"),
		},
		{
			name:    "a log that cannot be closed is kept with the undefined step",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, errClose, write{text: "step: a\n"}, write{text: "  undefined\n"}), nil).Once()
			},
			want: afterUndefinedA("close log: cannot close"),
		},
		{
			name:    "a scenario without steps errors and is logged",
			feature: stepless,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("empty")).Return(newLog(t, nil, write{text: "no steps\n"}), nil).Once()
			},
			want: []want{{name: "empty", outcome: service.OutcomeErrored, errs: []error{errNoSteps}, contains: []string{`executor: scenario has no steps: "empty"`}}},
		},
		{
			name:    "a scenario without steps keeps its place among the others",
			feature: mixed,
			want: []want{
				undefinedA,
				{name: "empty", outcome: service.OutcomeErrored, errs: []error{errNoSteps}},
				{name: "two", outcome: service.OutcomeErrored, errs: []error{service.ErrNotImplemented}},
			},
		},
		{
			name:    "a scenario without steps whose log cannot be opened",
			feature: stepless,
			setup: func(_ *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("empty")).Return(nil, errOpen).Once()
			},
			want: steplessErr(errOpen.Error()),
		},
		{
			name:    "a scenario without steps whose log cannot be written",
			feature: stepless,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("empty")).Return(newLog(t, nil, write{text: "no steps\n", err: errWrite}), nil).Once()
			},
			want: steplessErr("write log: disk full"),
		},
		{
			name:    "a scenario without steps whose log cannot be closed",
			feature: stepless,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *servicemock.MockBasedScenarioInitializer) {
				logs.On("Open", named("empty")).Return(newLog(t, errClose, write{text: "no steps\n"}), nil).Once()
			},
			want: steplessErr("close log: cannot close"),
		},
		{
			name:    "a timeout bounds the scenario, not its AfterScenario hooks",
			feature: oneStep,
			timeout: time.Hour,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("BeforeStep", mock.MatchedBy(hasDeadline(true)), mock.Anything).Return(nil).Once()
				hooks.On("AfterScenario", mock.MatchedBy(func(ctx context.Context) bool {
					return hasDeadline(false)(ctx) && ctx.Err() == nil
				}), "one", mock.Anything).Return(nil).Once()
			},
			want: []want{undefinedA},
		},
		{
			name:    "no timeout, no deadline",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("BeforeStep", mock.MatchedBy(hasDeadline(false)), mock.Anything).Return(nil).Once()
			},
			want: []want{undefinedA},
		},
		{
			name:    "a scenario godog did not run fails the suite",
			feature: unrun,
			wantMsg: "executor: godog ran 1 of 2 scenarios",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			logs, hooks := &MockBasedLogs{}, &servicemock.MockBasedScenarioInitializer{}
			if tt.setup != nil {
				tt.setup(t, logs, hooks)
			}
			allow(logs, hooks)
			s := suiteOf(t, tt.feature)
			s.Logs, s.Timeout = logs, tt.timeout
			monitor, events := recordEvents()
			s.Monitor = monitor

			// Act
			err := newSuiteRunner(zap.NewNop(), hooks.Initialize).Run(t.Context(), s)

			// Assert
			results := resultsOf(events())
			logs.AssertExpectations(t)
			hooks.AssertExpectations(t)
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			require.Len(t, results, len(tt.want))
			for i, w := range tt.want {
				w.assert(t, results[i])
			}
		})
	}
}

// TestSuiteRunnerRunCancelledBeforeStart covers a run cancelled before it began: every scenario
// is skipped, without a log opened or a hook run.
func TestSuiteRunnerRunCancelledBeforeStart(t *testing.T) {
	// Arrange
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	logs, hooks := &MockBasedLogs{}, &servicemock.MockBasedScenarioInitializer{}
	allow(logs, hooks)

	s := suiteOf(t, a)
	s.Logs = logs
	monitor, events := recordEvents()
	s.Monitor = monitor
	s.Admission = ctx

	// Act
	err := newSuiteRunner(zap.NewNop(), hooks.Initialize).Run(ctx, s)

	// Assert
	results := resultsOf(events())
	require.NoError(t, err)
	logs.AssertNotCalled(t, "Open", mock.Anything)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, mock.Anything)
	hooks.AssertNotCalled(t, "AfterScenario", mock.Anything, mock.Anything, mock.Anything)
	require.Len(t, results, 2)
	for _, got := range results {
		assert.Equal(t, service.OutcomeSkipped, got.Outcome, got.Scenario.Name)
		assert.ErrorIs(t, got.Err, errSkipped)
		assert.ErrorIs(t, got.Err, context.Canceled)
	}
}

// TestSuiteRunnerRunCancelledWhileRunning covers a run cancelled during its first scenario: that
// scenario still runs its AfterScenario hooks on a ctx that is not cancelled, and the
// scenarios that had not started are skipped.
func TestSuiteRunnerRunCancelledWhileRunning(t *testing.T) {
	// Arrange
	feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	logs, hooks := &MockBasedLogs{}, &servicemock.MockBasedScenarioInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	hooks.On("AfterScenario", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }), "one", mock.Anything).Return(nil).Once()
	allow(logs, hooks)

	s := suiteOf(t, feature)
	s.Logs = logs
	monitor, events := recordEvents()
	s.Monitor = monitor
	s.Admission = ctx

	// Act
	err := newSuiteRunner(zap.NewNop(), hooks.Initialize).Run(ctx, s)

	// Assert
	results := resultsOf(events())
	require.NoError(t, err)
	hooks.AssertExpectations(t)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	require.Len(t, results, 2)
	assert.Equal(t, service.OutcomeErrored, results[0].Outcome)
	assert.Equal(t, service.OutcomeSkipped, results[1].Outcome)
}

func TestSuiteRunnerRunDiscardLogs(t *testing.T) {
	// Arrange
	feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: empty\n")
	hooks := &servicemock.MockBasedScenarioInitializer{}
	allow(&MockBasedLogs{}, hooks)

	s := suiteOf(t, feature)
	monitor, events := recordEvents()
	s.Monitor = monitor

	// Act
	err := newSuiteRunner(zap.NewNop(), hooks.Initialize).Run(t.Context(), s)

	// Assert
	results := resultsOf(events())
	require.NoError(t, err)
	require.Len(t, results, 2)
	assert.ErrorIs(t, results[0].Err, service.ErrNotImplemented)
	assert.ErrorIs(t, results[1].Err, errNoSteps)
}

// TestSuiteRunnerRunSuite runs suites of several feature files, as the execution service builds them.
func TestSuiteRunnerRunSuite(t *testing.T) {
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: two\n    Given b\n  Scenario: empty\n")
	b := newFeature(t, "b.feature", "Feature: b\n  Scenario: one\n    Given a\n  Scenario: none\n")
	grouped := newFeature(t, "g.feature", "Feature: g\n  @sauron_group_g\n  Scenario: three\n    Given c\n  Scenario: four\n    Given d\n")
	tests := []struct {
		name      string
		features  []service.Feature
		tags      string
		want      []want
		wantPaths []string
	}{
		{
			name:     "the scenarios of every feature file, by file, each in the order written",
			features: []service.Feature{a, b},
			want: []want{
				{name: "two", outcome: service.OutcomeErrored, errs: []error{service.ErrNotImplemented}},
				{name: "empty", outcome: service.OutcomeErrored, errs: []error{errNoSteps}},
				{name: "one", outcome: service.OutcomeErrored, errs: []error{service.ErrNotImplemented}},
				{name: "none", outcome: service.OutcomeErrored, errs: []error{errNoSteps}},
			},
			wantPaths: []string{a.Source.Path, a.Source.Path, b.Source.Path, b.Source.Path},
		},
		{
			name:      "the tag filter keeps the suite's scenarios",
			features:  []service.Feature{only(grouped, "three")},
			tags:      "@sauron_group_g",
			want:      []want{{name: "three", outcome: service.OutcomeErrored, errs: []error{service.ErrNotImplemented}}},
			wantPaths: []string{grouped.Source.Path},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			hooks := &servicemock.MockBasedScenarioInitializer{}
			allow(&MockBasedLogs{}, hooks)
			s := suiteOf(t, tt.features...)
			s.Tags = tt.tags
			monitor, events := recordEvents()
			s.Monitor = monitor

			// Act
			err := newSuiteRunner(zap.NewNop(), hooks.Initialize).Run(t.Context(), s)

			// Assert
			results := resultsOf(events())
			require.NoError(t, err)
			require.Len(t, results, len(tt.want))
			paths := make([]string, 0, len(results))
			for i, w := range tt.want {
				w.assert(t, results[i])
				paths = append(paths, results[i].Scenario.Source.Path)
			}
			assert.Equal(t, tt.wantPaths, paths, "each result carries its own feature file")
		})
	}
}

func TestSuiteRunnerRunFeatureDir(t *testing.T) {
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	b := newFeature(t, "b.feature", "Feature: b\n  Scenario: three\n    Given c\n")

	t.Run("each feature file of a suite gets one folder, made on first use and removed after", func(t *testing.T) {
		// Arrange
		s := suiteOf(t, a, b)
		dirs := map[string][]string{}
		initializer := func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				got, err := dir(p.Uri)
				require.NoError(t, err)
				assert.DirExists(t, got)
				dirs[p.Uri] = append(dirs[p.Uri], got)
				return ctx, nil
			})
		}

		// Act
		err := newSuiteRunner(zap.NewNop(), initializer).Run(t.Context(), s)

		// Assert
		require.NoError(t, err)
		require.Len(t, dirs[a.Source.Path], 2)
		assert.Equal(t, dirs[a.Source.Path][0], dirs[a.Source.Path][1], "the scenarios of one file share its folder")
		require.Len(t, dirs[b.Source.Path], 1)
		for path, got := range dirs {
			assert.Equal(t, s.Root, filepath.Dir(got[0]))
			assert.True(t, strings.HasPrefix(filepath.Base(got[0]), featureName(path)+"-"), "%s is named after %s", got[0], path)
			assert.NoDirExists(t, got[0])
		}
	})

	t.Run("each attempt at a feature file gets a folder of its own", func(t *testing.T) {
		// Arrange
		s := suiteOf(t, b)
		var dirs []string
		initializer := func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				got, err := dir(p.Uri)
				dirs = append(dirs, got)
				return ctx, err
			})
		}
		exec := newSuiteRunner(zap.NewNop(), initializer)

		// Act
		for range 2 {
			err := exec.Run(t.Context(), s)
			require.NoError(t, err)
		}

		// Assert
		require.Len(t, dirs, 2)
		assert.NotEqual(t, dirs[0], dirs[1])
	})

	t.Run("a folder that cannot be made errors the scenario that asks for it", func(t *testing.T) {
		// Arrange
		s := suiteOf(t, b)
		s.Root = filepath.Join(t.TempDir(), "missing")
		initializer := func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				_, err := dir(p.Uri)
				return ctx, err
			})
		}
		monitor, events := recordEvents()
		s.Monitor = monitor

		// Act
		err := newSuiteRunner(zap.NewNop(), initializer).Run(t.Context(), s)

		// Assert
		results := resultsOf(events())
		require.NoError(t, err)
		require.Len(t, results, 1)
		want{name: "three", outcome: service.OutcomeErrored, errs: []error{errSetup}, contains: []string{"executor: feature dir"}}.assert(t, results[0])
	})

	t.Run("a folder that cannot be removed fails the suite", func(t *testing.T) {
		// Arrange
		requireLockable(t)
		var locked string
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		initializer := func(dir service.FeatureDir, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				got, err := dir(p.Uri)
				require.NoError(t, err)
				locked, err = lock(got)
				return ctx, err
			})
		}

		// Act
		err := newSuiteRunner(zap.NewNop(), initializer).Run(t.Context(), suiteOf(t, b))

		// Assert
		require.ErrorContains(t, err, "executor: remove feature dir")
	})
}

func TestEmptyFSOpensNothing(t *testing.T) {
	// Act
	_, err := emptyFS{}.Open("a.feature")

	// Assert
	require.ErrorIs(t, err, fs.ErrNotExist)
}
