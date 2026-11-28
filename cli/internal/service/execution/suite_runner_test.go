package execution

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/execution/report"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

// suiteOf is a suite of features, without a timeout or a monitor that keeps anything,
// that runs one scenario at a time, admitted for the test.
func suiteOf(t *testing.T, features ...service.Feature) suite {
	t.Helper()
	return suite{
		Features: features, Root: t.TempDir(), Concurrency: 1, Slots: pond.NewPool(4), Admission: t.Context(),
		Monitor: service.MonitorFunc(func(service.Event) {}),
	}
}

// only keeps of f the scenarios named names.
func only(f service.Feature, names ...string) service.Feature {
	f.Pickles = slices.DeleteFunc(slices.Clone(f.Pickles), func(p *messages.Pickle) bool { return !slices.Contains(names, p.Name) })
	return f
}

// allow lets every hook pass, for what a case does not set itself; expectations set before
// it take precedence.
func allow(hooks *servicemock.MockBasedScenarioInitializer) {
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

	tests := []struct {
		name    string
		feature service.Feature
		timeout time.Duration
		setup   func(hooks *servicemock.MockBasedScenarioInitializer)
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
			name:    "runs the hooks around the scenario and its step",
			feature: oneStep,
			setup: func(hooks *servicemock.MockBasedScenarioInitializer) {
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
			setup: func(hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("BeforeScenario", mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: []want{{name: "one", outcome: service.OutcomeFailed, errs: []error{errHook}}},
		},
		{
			name:    "a before step hook fails the scenario",
			feature: oneStep,
			setup: func(hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("BeforeStep", mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: []want{{name: "one", outcome: service.OutcomeFailed, errs: []error{errHook}}},
		},
		{
			name:    "an after step hook error is kept with the undefined step",
			feature: oneStep,
			setup: func(hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("AfterStep", mock.Anything, mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: afterUndefinedA(errHook.Error()),
		},
		{
			name:    "an after scenario hook error is kept with the undefined step",
			feature: oneStep,
			setup: func(hooks *servicemock.MockBasedScenarioInitializer) {
				hooks.On("AfterScenario", mock.Anything, mock.Anything, mock.Anything).Return(errHook).Once()
			},
			want: afterUndefinedA(errHook.Error()),
		},
		{
			name:    "a scenario without steps errors",
			feature: stepless,
			want:    []want{{name: "empty", outcome: service.OutcomeErrored, errs: []error{errNoSteps}, contains: []string{`executor: scenario has no steps: "empty"`}}},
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
			name:    "a timeout bounds the scenario, not its AfterScenario hooks",
			feature: oneStep,
			timeout: time.Hour,
			setup: func(hooks *servicemock.MockBasedScenarioInitializer) {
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
			setup: func(hooks *servicemock.MockBasedScenarioInitializer) {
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
			hooks := &servicemock.MockBasedScenarioInitializer{}
			if tt.setup != nil {
				tt.setup(hooks)
			}
			allow(hooks)
			s := suiteOf(t, tt.feature)
			s.Timeout = tt.timeout
			monitor, events := recordEvents()
			s.Monitor = monitor

			// Act
			err := newSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize).Run(t.Context(), s)

			// Assert
			results := resultsOf(events())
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
// is skipped, without a hook run.
func TestSuiteRunnerRunCancelledBeforeStart(t *testing.T) {
	// Arrange
	a := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	hooks := &servicemock.MockBasedScenarioInitializer{}
	allow(hooks)

	s := suiteOf(t, a)
	monitor, events := recordEvents()
	s.Monitor = monitor
	s.Admission = ctx

	// Act
	err := newSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize).Run(ctx, s)

	// Assert
	results := resultsOf(events())
	require.NoError(t, err)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, mock.Anything)
	hooks.AssertNotCalled(t, "AfterScenario", mock.Anything, mock.Anything, mock.Anything)
	require.Len(t, results, 2)
	for _, got := range results {
		assert.Equal(t, service.OutcomeCancelled, got.Outcome, got.Scenario.Name)
		assert.ErrorIs(t, got.Err, errSkipped)
		assert.ErrorIs(t, got.Err, context.Canceled)
	}
}

// TestSuiteRunnerRunCancelledWhileRunning covers a run cancelled during its first scenario: that
// scenario still runs its AfterScenario hooks on a ctx that is not cancelled, and it and the
// scenarios that had not started are cancelled.
func TestSuiteRunnerRunCancelledWhileRunning(t *testing.T) {
	// Arrange
	feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hooks := &servicemock.MockBasedScenarioInitializer{}
	hooks.On("BeforeScenario", mock.Anything, "one").Run(func(mock.Arguments) { cancel() }).Return(nil).Once()
	hooks.On("AfterScenario", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }), "one", mock.Anything).Return(nil).Once()
	allow(hooks)

	s := suiteOf(t, feature)
	monitor, events := recordEvents()
	s.Monitor = monitor
	s.Admission = ctx

	// Act
	err := newSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize).Run(ctx, s)

	// Assert
	results := resultsOf(events())
	require.NoError(t, err)
	hooks.AssertExpectations(t)
	hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, "two")
	require.Len(t, results, 2)
	assert.Equal(t, service.OutcomeCancelled, results[0].Outcome)
	assert.Equal(t, service.OutcomeCancelled, results[1].Outcome)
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
			allow(hooks)
			s := suiteOf(t, tt.features...)
			s.Tags = tt.tags
			monitor, events := recordEvents()
			s.Monitor = monitor

			// Act
			err := newSuiteRunner(zap.NewNop(), noopTracer, hooks.Initialize).Run(t.Context(), s)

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
		initializer := func(dir service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				got, err := dir(p.Uri)
				require.NoError(t, err)
				assert.DirExists(t, got)
				dirs[p.Uri] = append(dirs[p.Uri], got)
				return ctx, nil
			})
		}

		// Act
		err := newSuiteRunner(zap.NewNop(), noopTracer, initializer).Run(t.Context(), s)

		// Assert
		require.NoError(t, err)
		require.Len(t, dirs[a.Source.Path], 2)
		assert.Equal(t, dirs[a.Source.Path][0], dirs[a.Source.Path][1], "the scenarios of one file share its folder")
		require.Len(t, dirs[b.Source.Path], 1)
		for path, got := range dirs {
			assert.Equal(t, s.Root, filepath.Dir(got[0]))
			assert.True(t, strings.HasPrefix(filepath.Base(got[0]), report.FeatureName(path)+"-"), "%s is named after %s", got[0], path)
			assert.NoDirExists(t, got[0])
		}
	})

	t.Run("each attempt at a feature file gets a folder of its own", func(t *testing.T) {
		// Arrange
		s := suiteOf(t, b)
		var dirs []string
		initializer := func(dir service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				got, err := dir(p.Uri)
				dirs = append(dirs, got)
				return ctx, err
			})
		}
		exec := newSuiteRunner(zap.NewNop(), noopTracer, initializer)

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
		initializer := func(dir service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				_, err := dir(p.Uri)
				return ctx, err
			})
		}
		monitor, events := recordEvents()
		s.Monitor = monitor

		// Act
		err := newSuiteRunner(zap.NewNop(), noopTracer, initializer).Run(t.Context(), s)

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
		initializer := func(dir service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				got, err := dir(p.Uri)
				require.NoError(t, err)
				locked, err = lock(got)
				return ctx, err
			})
		}

		// Act
		err := newSuiteRunner(zap.NewNop(), noopTracer, initializer).Run(t.Context(), suiteOf(t, b))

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

// TestSuiteRunnerRunTraces runs scenarios on the suite runner's tracer, and checks the trace id
// ScenarioStartedEvent carries.
func TestSuiteRunnerRunTraces(t *testing.T) {
	tests := []struct {
		name   string
		tracer trace.Tracer
		// wantTraced says whether each scenario has a trace of its own.
		wantTraced bool
	}{
		{name: "a recording tracer: a trace id per scenario", tracer: sdktrace.NewTracerProvider().Tracer("test"), wantTraced: true},
		{name: "a no-op tracer: no trace id", tracer: noopTracer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given a\n"))
			monitor, events := recordEvents()
			s.Monitor = monitor
			initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
				sc.Step(`^a$`, func() error { return nil })
			}

			// Act
			err := newSuiteRunner(zap.NewNop(), tt.tracer, initializer).Run(t.Context(), s)

			// Assert
			require.NoError(t, err)
			ids := traceIDsOf(events())
			require.Len(t, ids, 2)
			if !tt.wantTraced {
				assert.Equal(t, []string{"", ""}, ids)
				return
			}
			assert.NotEmpty(t, ids[0])
			assert.NotEqual(t, ids[0], ids[1])
		})
	}
}

func TestWithoutStepless(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		pickles []string
	}{
		{
			name:    "scenarios with steps are returned as given",
			input:   "Feature: f\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
			want:    "Feature: f\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n",
			pickles: []string{"one:2", "two:4"},
		},
		{
			name:    "a stepless scenario goes with its tags and description",
			input:   "Feature: f\n\n  @a\n  Scenario: empty\n    a description\n  Scenario: full\n    Given a\n",
			want:    "Feature: f\n\n\n\n\n  Scenario: full\n    Given a\n",
			pickles: []string{"full:6"},
		},
		{
			name:    "a stepless scenario last in the file",
			input:   "Feature: f\n  Scenario: one\n    Given a\n  Scenario: empty\n  # a comment\n",
			want:    "Feature: f\n  Scenario: one\n    Given a\n\n\n",
			pickles: []string{"one:2"},
		},
		{
			name:    "the next rule keeps its tag and its scenarios",
			input:   "Feature: f\n  Rule: r1\n    Scenario: one\n      Given a\n    Scenario: empty\n  @b\n  Rule: r2\n    Scenario: two\n      Given b\n",
			want:    "Feature: f\n  Rule: r1\n    Scenario: one\n      Given a\n\n  @b\n  Rule: r2\n    Scenario: two\n      Given b\n",
			pickles: []string{"one:3", "two:8"},
		},
		{
			name:    "a stepless outline goes with its examples",
			input:   "Feature: f\n  Scenario Outline: empty <x>\n    Examples:\n      | x |\n      | 1 |\n  Scenario: full\n    Given a\n",
			want:    "Feature: f\n\n\n\n\n  Scenario: full\n    Given a\n",
			pickles: []string{"full:6"},
		},
		{
			name:    "a background's steps are not the scenario's",
			input:   "Feature: f\n  Background:\n    Given a\n  Scenario: empty\n  Scenario: full\n    Given b\n",
			want:    "Feature: f\n  Background:\n    Given a\n\n  Scenario: full\n    Given b\n",
			pickles: []string{"full:5"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			newID := (&messages.Incrementing{}).NewId

			// Act
			got, err := withoutStepless([]byte(tt.input))

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
			doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(got), newID)
			require.NoError(t, err)
			var pickles []string
			for _, p := range gherkin.Pickles(*doc, "f.feature", newID) {
				pickles = append(pickles, fmt.Sprintf("%s:%d", p.Name, lineOf(doc, p)))
			}
			assert.Equal(t, tt.pickles, pickles)
		})
	}
}

// lineOf is the line of the scenario p was compiled from.
func lineOf(doc *messages.GherkinDocument, p *messages.Pickle) int64 {
	var scenarios []*messages.Scenario
	for _, child := range doc.Feature.Children {
		if child.Scenario != nil {
			scenarios = append(scenarios, child.Scenario)
		}
		if child.Rule != nil {
			for _, rc := range child.Rule.Children {
				if rc.Scenario != nil {
					scenarios = append(scenarios, rc.Scenario)
				}
			}
		}
	}
	for _, sc := range scenarios {
		if slices.Contains(p.AstNodeIds, sc.Id) {
			return sc.Location.Line
		}
	}
	return 0
}

// TestSuiteRunnerRunSteplessHoldsNoSlot covers a scenario without steps beside one with, at one
// slot: godog never sees the first, so it calls no initializer for it and it takes no slot that
// no hook would give back.
func TestSuiteRunnerRunSteplessHoldsNoSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		feature := newFeature(t, "a.feature", "Feature: a\n  Scenario: empty\n  Scenario: full\n    Given passes\n")
		s := suiteOf(t, feature)
		s.Slots = pond.NewPool(1)
		monitor, events := recordEvents()
		s.Monitor = monitor
		initialized := 0
		initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
			initialized++
			sc.Step(`^passes$`, func() error { return nil })
		}

		// Act
		err := newSuiteRunner(zap.NewNop(), noopTracer, initializer).Run(t.Context(), s)

		// Assert
		require.NoError(t, err)
		synctest.Wait()
		assert.Zero(t, s.Slots.RunningWorkers(), "every slot is back")
		assert.Equal(t, 1, initialized, "initializer calls")
		var got []string
		for _, e := range events() {
			switch e := e.(type) {
			case service.ScenarioStartedEvent:
				got = append(got, "started "+e.Scenario.Name)
			case service.ScenarioFinishedEvent:
				got = append(got, fmt.Sprintf("finished %s %s %s", e.Result.Scenario.Name, e.Result.Outcome, e.Result.Reason))
			}
		}
		assert.Equal(t, []string{"finished empty ERRORED NO-STEPS", "started full", "finished full PASSED "}, got)
	})
}
