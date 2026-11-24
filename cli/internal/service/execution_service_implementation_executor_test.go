package service

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/integration"
)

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
	return mock.MatchedBy(func(s Scenario) bool { return s.Name == name })
}

// allow lets every hook pass and every log accept anything, for what a case does not
// set itself; expectations set before it take precedence.
func allow(logs *MockBasedLogs, hooks *MockBasedInitializer) {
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
	outcome  Outcome
	errs     []error
	contains []string
}

// assert checks one scenario's result against w.
func (w want) assert(t *testing.T, got ScenarioResult) {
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

func TestExecute(t *testing.T) {
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n    Then c\n")
	oneStep := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")
	stepless := newFeature(t, "empty.feature", "Feature: a\n  Scenario: empty\n")
	mixed := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: empty\n  Scenario: two\n    Given b\n")
	unrun := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")
	unrun.Pickles = append(unrun.Pickles, unrun.Pickles[0])

	undefinedA := want{name: "one", outcome: OutcomeErrored, errs: []error{ErrNotImplemented}, contains: []string{`executor: step not implemented: "a"`}}
	afterUndefinedA := func(contains string) []want {
		w := undefinedA
		w.contains = append([]string{contains}, w.contains...)
		return []want{w}
	}
	setupErr := func(contains string) []want {
		return []want{{name: "one", outcome: OutcomeErrored, errs: []error{errSetup}, contains: []string{contains}}}
	}
	steplessErr := func(contains string) []want {
		return []want{{name: "empty", outcome: OutcomeErrored, errs: []error{errNoSteps, errSetup}, contains: []string{contains}}}
	}

	tests := []struct {
		name    string
		feature Feature
		timeout time.Duration
		setup   func(t *testing.T, logs *MockBasedLogs, hooks *MockBasedInitializer)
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
				{name: "two", outcome: OutcomeErrored, errs: []error{ErrNotImplemented}, contains: []string{`executor: step not implemented: "b"`}},
			},
		},
		{
			name:    "logs each step and its status",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, nil, write{text: "step: a\n"}, write{text: "  undefined\n"}), nil).Once()
			},
			want: []want{undefinedA},
		},
		{
			name:    "runs the hooks around the scenario and its step",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *MockBasedInitializer) {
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
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *MockBasedInitializer) {
				hooks.On("BeforeScenario", mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: []want{{name: "one", outcome: OutcomeFailed, errs: []error{errHook}}},
		},
		{
			name:    "a before step hook fails the scenario",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *MockBasedInitializer) {
				hooks.On("BeforeStep", mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: []want{{name: "one", outcome: OutcomeFailed, errs: []error{errHook}}},
		},
		{
			name:    "an after step hook error is kept with the undefined step",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *MockBasedInitializer) {
				hooks.On("AfterStep", mock.Anything, mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: afterUndefinedA(errHook.Error()),
		},
		{
			name:    "an after scenario hook error is kept with the undefined step",
			feature: oneStep,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *MockBasedInitializer) {
				hooks.On("AfterScenario", mock.Anything, mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: afterUndefinedA(errHook.Error()),
		},
		{
			name:    "a log that cannot be opened errors the scenario",
			feature: oneStep,
			setup: func(_ *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("one")).Return(nil, errOpen).Once()
			},
			want: setupErr(errOpen.Error()),
		},
		{
			name:    "a step that cannot be logged errors the scenario",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, nil, write{text: "step: a\n", err: errWrite}, write{text: "  failed\n"}), nil).Once()
			},
			want: setupErr("write log: disk full"),
		},
		{
			name:    "a step status that cannot be logged is kept with the undefined step",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, nil, write{text: "step: a\n"}, write{text: "  undefined\n", err: errWrite}), nil).Once()
			},
			want: afterUndefinedA("write log: disk full"),
		},
		{
			name:    "a log that cannot be closed is kept with the undefined step",
			feature: oneStep,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("one")).Return(newLog(t, errClose, write{text: "step: a\n"}, write{text: "  undefined\n"}), nil).Once()
			},
			want: afterUndefinedA("close log: cannot close"),
		},
		{
			name:    "a scenario without steps errors and is logged",
			feature: stepless,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("empty")).Return(newLog(t, nil, write{text: "no steps\n"}), nil).Once()
			},
			want: []want{{name: "empty", outcome: OutcomeErrored, errs: []error{errNoSteps}, contains: []string{`executor: scenario has no steps: "empty"`}}},
		},
		{
			name:    "a scenario without steps keeps its place among the others",
			feature: mixed,
			want: []want{
				undefinedA,
				{name: "empty", outcome: OutcomeErrored, errs: []error{errNoSteps}},
				{name: "two", outcome: OutcomeErrored, errs: []error{ErrNotImplemented}},
			},
		},
		{
			name:    "a scenario without steps whose log cannot be opened",
			feature: stepless,
			setup: func(_ *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("empty")).Return(nil, errOpen).Once()
			},
			want: steplessErr(errOpen.Error()),
		},
		{
			name:    "a scenario without steps whose log cannot be written",
			feature: stepless,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("empty")).Return(newLog(t, nil, write{text: "no steps\n", err: errWrite}), nil).Once()
			},
			want: steplessErr("write log: disk full"),
		},
		{
			name:    "a scenario without steps whose log cannot be closed",
			feature: stepless,
			setup: func(t *testing.T, logs *MockBasedLogs, _ *MockBasedInitializer) {
				logs.On("Open", named("empty")).Return(newLog(t, errClose, write{text: "no steps\n"}), nil).Once()
			},
			want: steplessErr("close log: cannot close"),
		},
		{
			name:    "a timeout bounds the scenario, not its AfterScenario hooks",
			feature: oneStep,
			timeout: time.Hour,
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *MockBasedInitializer) {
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
			setup: func(_ *testing.T, _ *MockBasedLogs, hooks *MockBasedInitializer) {
				hooks.On("BeforeStep", mock.MatchedBy(hasDeadline(false)), mock.Anything).Return(nil).Once()
			},
			want: []want{undefinedA},
		},
		{
			name:    "a scenario godog did not run fails the batch",
			feature: unrun,
			wantMsg: "executor: godog ran 1 of 2 scenarios",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			logs, hooks := &MockBasedLogs{}, &MockBasedInitializer{}
			if tt.setup != nil {
				tt.setup(t, logs, hooks)
			}
			allow(logs, hooks)
			b := batch{Feature: tt.feature, Root: t.TempDir(), Logs: logs, Timeout: tt.timeout}

			// Act
			report, err := newExecutor(zap.NewNop(), hooks.Initialize).Execute(t.Context(), b)

			// Assert
			logs.AssertExpectations(t)
			hooks.AssertExpectations(t)
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			require.Len(t, report.Scenarios, len(tt.want))
			for i, w := range tt.want {
				w.assert(t, report.Scenarios[i])
			}
		})
	}
}

// TestExecuteCancelledBeforeStart covers a run cancelled before it began: every scenario
// is skipped, without a log opened or a hook run.
func TestExecuteCancelledBeforeStart(t *testing.T) {
	// Arrange
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	logs, hooks := &MockBasedLogs{}, &MockBasedInitializer{}
	allow(logs, hooks)

	// Act
	report, err := newExecutor(zap.NewNop(), hooks.Initialize).Execute(ctx, batch{Feature: a, Root: t.TempDir(), Logs: logs})

	// Assert
	require.NoError(t, err)
	logs.AssertNotCalled(t, "Open", mock.Anything)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, mock.Anything)
	hooks.AssertNotCalled(t, "AfterScenario", mock.Anything, mock.Anything, mock.Anything)
	require.Len(t, report.Scenarios, 2)
	for _, got := range report.Scenarios {
		assert.Equal(t, OutcomeSkipped, got.Outcome, got.Scenario.Name)
		assert.ErrorIs(t, got.Err, errSkipped)
		assert.ErrorIs(t, got.Err, context.Canceled)
	}
}

// TestExecuteCancelledWhileRunning covers a run cancelled during its first scenario: that
// scenario still runs its AfterScenario hooks on a ctx that is not cancelled, and the
// scenarios that had not started are skipped.
func TestExecuteCancelledWhileRunning(t *testing.T) {
	// Arrange
	feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	logs, hooks := &MockBasedLogs{}, &MockBasedInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	hooks.On("AfterScenario", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }), "one", mock.Anything).Return(nil).Once()
	allow(logs, hooks)

	// Act
	report, err := newExecutor(zap.NewNop(), hooks.Initialize).Execute(ctx, batch{Feature: feature, Root: t.TempDir(), Logs: logs})

	// Assert
	require.NoError(t, err)
	hooks.AssertExpectations(t)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	require.Len(t, report.Scenarios, 2)
	assert.Equal(t, OutcomeErrored, report.Scenarios[0].Outcome)
	assert.Equal(t, OutcomeSkipped, report.Scenarios[1].Outcome)
}

func TestExecuteDiscardLogs(t *testing.T) {
	// Arrange
	feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: empty\n")
	hooks := &MockBasedInitializer{}
	allow(&MockBasedLogs{}, hooks)

	// Act
	report, err := newExecutor(zap.NewNop(), hooks.Initialize).Execute(t.Context(), batch{Feature: feature, Root: t.TempDir(), Logs: discardLogs{}})

	// Assert
	require.NoError(t, err)
	require.Len(t, report.Scenarios, 2)
	assert.ErrorIs(t, report.Scenarios[0].Err, ErrNotImplemented)
	assert.ErrorIs(t, report.Scenarios[1].Err, errNoSteps)
}

func TestExecuteFeatureDir(t *testing.T) {
	feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")

	t.Run("each attempt at a feature file gets a folder of its own", func(t *testing.T) {
		// Arrange
		root := t.TempDir()
		var dirs []string
		initializer := func(f integration.Feature, _ *godog.ScenarioContext) { dirs = append(dirs, f.Dir) }
		exec := newExecutor(zap.NewNop(), initializer)

		// Act
		for range 2 {
			_, err := exec.Execute(t.Context(), batch{Feature: feature, Root: root, Logs: discardLogs{}})
			require.NoError(t, err)
		}

		// Assert
		require.Len(t, dirs, 2)
		assert.NotEqual(t, dirs[0], dirs[1])
		for _, dir := range dirs {
			assert.Equal(t, root, filepath.Dir(dir))
			assert.True(t, strings.HasPrefix(filepath.Base(dir), "a-"), dir)
			assert.NoDirExists(t, dir)
		}
	})

	t.Run("a folder that cannot be made fails the batch before any scenario", func(t *testing.T) {
		// Arrange
		called := false
		initializer := func(integration.Feature, *godog.ScenarioContext) { called = true }

		// Act
		_, err := newExecutor(zap.NewNop(), initializer).Execute(t.Context(), batch{Feature: feature, Root: filepath.Join(t.TempDir(), "missing")})

		// Assert
		require.ErrorContains(t, err, "executor: feature dir")
		assert.False(t, called)
	})

	t.Run("a folder that cannot be removed fails the batch", func(t *testing.T) {
		// Arrange
		requireLockable(t)
		root := t.TempDir()
		var locked string
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		initializer := func(f integration.Feature, _ *godog.ScenarioContext) { locked, _ = lock(f.Dir) }

		// Act
		_, err := newExecutor(zap.NewNop(), initializer).Execute(t.Context(), batch{Feature: feature, Root: root, Logs: discardLogs{}})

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
