package execution

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// describe is an event as the tracker's tests compare it: when it came, after start, and
// what it says. A step's error shows only as present or not.
func describe(start time.Time, e service.Event) string {
	switch e := e.(type) {
	case service.ScenarioStartedEvent:
		return fmt.Sprintf("%s started %s", e.At.Sub(start), e.Scenario.Name)
	case service.StepStartedEvent:
		return fmt.Sprintf("%s step %d started", e.At.Sub(start), e.Index)
	case service.StepFinishedEvent:
		text := fmt.Sprintf("%s step %d %s", e.At.Sub(start), e.Index, e.Status)
		if e.Err != nil {
			text += " (error)"
		}
		return text
	case service.ScenarioFinishedEvent:
		return fmt.Sprintf("%s finished %s %s", e.At.Sub(start), e.Result.Scenario.Name, e.Result.Outcome)
	case service.ScenarioEngineActivityChangedEvent:
		return fmt.Sprintf("%s activity %s on %s", e.At.Sub(start), e.Scenario.Name, e.Activity.Branch)
	default:
		return fmt.Sprintf("unexpected %T", e)
	}
}

func describeAll(start time.Time, events []service.Event) []string {
	described := make([]string, 0, len(events))
	for _, e := range events {
		described = append(described, describe(start, e))
	}
	return described
}

// trackerSteps binds the steps the tracker's features use, and fails the setup with setupErr
// and the cleanup with cleanupErr.
func trackerSteps(setupErr, cleanupErr error) service.ScenarioInitializer {
	return func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
			return ctx, setupErr
		})
		sc.Step(`^passes$`, func() error {
			time.Sleep(3 * time.Second)
			return nil
		})
		sc.Step(`^fails$`, func() error { return errBoom })
		sc.Step(`^is pending$`, func() error { return godog.ErrPending })
		sc.Step(`^waits for the deadline$`, func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		})
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			return ctx, cleanupErr
		})
	}
}

// TestScenarioEventTrackerEvents runs one scenario in a bubble, on the real suite runner, and
// pins the events its monitor receives and the result its ScenarioFinishedEvent carries. A
// passing step takes three seconds.
func TestScenarioEventTrackerEvents(t *testing.T) {
	type wantResult struct {
		outcome    service.Outcome
		reason     service.OutcomeReason
		step       int
		stepStatus service.StepStatus
		duration   time.Duration
	}
	tests := []struct {
		name       string
		feature    string
		timeout    time.Duration
		setupErr   error
		cleanupErr error
		// cancelled cancels the run before the scenario.
		cancelled  bool
		wantEvents []string
		wantResult wantResult
		wantErr    error
		wantMsg    string
	}{
		{
			name:    "passed",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"3s step 0 PASSED",
				"3s finished s PASSED",
			},
			wantResult: wantResult{outcome: service.OutcomePassed, step: 1, stepStatus: service.StepStatusPassed, duration: 3 * time.Second},
		},
		{
			name:    "failed: the steps after the failing one are skipped",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n    When fails\n    Then passes\n",
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"3s step 0 PASSED",
				"3s step 1 started",
				"3s step 1 FAILED (error)",
				"3s step 2 started",
				"3s step 2 SKIPPED",
				"3s finished s FAILED",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed, step: 2, stepStatus: service.StepStatusFailed, duration: 3 * time.Second},
			wantErr:    errBoom,
			wantMsg:    "boom",
		},
		{
			name:    "undefined",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n    When is not defined\n    Then passes\n",
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"3s step 0 PASSED",
				"3s step 1 started",
				"3s step 1 ERRORED (error)",
				"3s step 2 started",
				"3s step 2 SKIPPED",
				"3s finished s ERRORED",
			},
			wantResult: wantResult{outcome: service.OutcomeErrored, reason: service.OutcomeReasonUndefined, step: 2, stepStatus: service.StepStatusErrored, duration: 3 * time.Second},
			wantErr:    service.ErrNotImplemented,
			wantMsg:    `executor: step not implemented: "is not defined"`,
		},
		{
			name:    "pending: errored at the pending step",
			feature: "Feature: f\n  Scenario: s\n    Given is pending\n    Then passes\n",
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"0s step 0 ERRORED (error)",
				"0s step 1 started",
				"0s step 1 SKIPPED",
				"0s finished s ERRORED",
			},
			wantResult: wantResult{outcome: service.OutcomeErrored, step: 1, stepStatus: service.StepStatusErrored},
			wantErr:    godog.ErrPending,
			wantMsg:    "step implementation is pending",
		},
		{
			name:       "stepless: finished without starting",
			feature:    "Feature: f\n  Scenario: s\n",
			wantEvents: []string{"0s finished s ERRORED"},
			wantResult: wantResult{outcome: service.OutcomeErrored, reason: service.OutcomeReasonNoSteps},
			wantErr:    errNoSteps,
			wantMsg:    `executor: scenario has no steps: "s"`,
		},
		{
			name:       "stepless: skipped like the others when the run was cancelled before it",
			feature:    "Feature: f\n  Scenario: s\n",
			cancelled:  true,
			wantEvents: []string{"0s finished s CANCELLED"},
			wantResult: wantResult{outcome: service.OutcomeCancelled},
			wantErr:    context.Canceled,
			wantMsg:    "executor: run cancelled: context canceled",
		},
		{
			name:       "skipped before init: the run was cancelled before the scenario",
			feature:    "Feature: f\n  Scenario: s\n    Given passes\n",
			cancelled:  true,
			wantEvents: []string{"0s finished s CANCELLED"},
			wantResult: wantResult{outcome: service.OutcomeCancelled},
			wantErr:    context.Canceled,
			wantMsg:    "executor: run cancelled: context canceled",
		},
		{
			name:    "timed out",
			feature: "Feature: f\n  Scenario: s\n    Given waits for the deadline\n    Then passes\n",
			timeout: time.Hour,
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"1h0m0s step 0 FAILED (error)",
				"1h0m0s step 1 started",
				"1h0m0s step 1 SKIPPED",
				"1h0m0s finished s FAILED",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed, reason: service.OutcomeReasonTimedOut, step: 1, stepStatus: service.StepStatusFailed, duration: time.Hour},
			wantErr:    context.DeadlineExceeded,
			wantMsg:    "context deadline exceeded",
		},
		{
			name:     "setup failed: no step ran, so every step is skipped and none is the one it stopped at",
			feature:  "Feature: f\n  Scenario: s\n    Given passes\n    Then passes\n",
			setupErr: errHook,
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"0s step 0 SKIPPED",
				"0s step 1 started",
				"0s step 1 SKIPPED",
				"0s finished s FAILED",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed},
			wantErr:    errHook,
			wantMsg:    "hook failed",
		},
		{
			name:       "cleanup failed: finished after the cleanup, with its error, at a step that passed",
			feature:    "Feature: f\n  Scenario: s\n    Given passes\n",
			cleanupErr: errHook,
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"3s step 0 PASSED",
				"3s finished s FAILED",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed, step: 1, stepStatus: service.StepStatusPassed, duration: 3 * time.Second},
			wantErr:    errHook,
			wantMsg:    "hook failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				start := time.Now()
				feature := newFeature(t, "f.feature", tt.feature)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tt.cancelled {
					cancel()
				}
				monitor, events := recordEvents()
				s := suiteOf(t, feature)
				s.Timeout, s.Monitor = tt.timeout, monitor
				s.Admission = ctx

				// Act
				err := newSuiteRunner(zap.NewNop(), noopTracer, trackerSteps(tt.setupErr, tt.cleanupErr)).Run(ctx, s)

				// Assert
				require.NoError(t, err)
				got := events()
				assert.Equal(t, tt.wantEvents, describeAll(start, got))
				require.NotEmpty(t, got)
				finished, ok := got[len(got)-1].(service.ScenarioFinishedEvent)
				require.True(t, ok, "the last event is the scenario's ScenarioFinishedEvent")
				result := finished.Result
				assert.Equal(t, feature.Source, result.Scenario.Source)
				assert.Equal(t, tt.wantResult, wantResult{outcome: result.Outcome, reason: result.Reason, step: result.Step, stepStatus: result.StepStatus, duration: result.Duration})
				if tt.wantErr == nil {
					assert.NoError(t, result.Err)
					return
				}
				assert.ErrorIs(t, result.Err, tt.wantErr)
				assert.ErrorContains(t, result.Err, tt.wantMsg)
			})
		})
	}
}

// activitySteps binds a step that passes and, when reports is set, reports after each step the
// activity of a scenario that works on a branch named after it, as the integration root does.
func activitySteps(reports bool) service.ScenarioInitializer {
	return func(_ service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		var scenario *godog.Scenario
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			scenario = p
			return ctx, nil
		})
		sc.Step(`^passes$`, func() error { return nil })
		sc.StepContext().After(func(ctx context.Context, _ *godog.Step, _ godog.StepResultStatus, _ error) (context.Context, error) {
			if reports {
				report(scenario, activityOn(scenario.Name))
			}
			return ctx, nil
		})
	}
}

func activityOn(branch string) service.EngineActivity {
	return service.EngineActivity{
		Branch:    branch,
		Workflows: []service.WorkflowRun{{ID: "run-" + branch, URL: "https://ci.local/runs/run-" + branch}},
	}
}

func activityChangedIn(events []service.Event) []service.ScenarioEngineActivityChangedEvent {
	var changed []service.ScenarioEngineActivityChangedEvent
	for _, e := range events {
		if c, ok := e.(service.ScenarioEngineActivityChangedEvent); ok {
			changed = append(changed, c)
		}
	}
	return changed
}

// TestScenarioEventTrackerActivity runs scenarios in a bubble, on the real suite runner, with an
// initializer whose step hook reports activity, and pins the ScenarioEngineActivityChangedEvent the
// monitor receives: when, for which planned scenario, with which activity.
func TestScenarioEventTrackerActivity(t *testing.T) {
	tests := []struct {
		name         string
		feature      string
		concurrency  int
		reports      bool
		wantEvents   []string
		wantActivity []string
	}{
		{
			name:    "sent between the step's start and its end, for its scenario",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			reports: true,
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"0s activity s on s",
				"0s step 0 PASSED",
				"0s finished s PASSED",
			},
			wantActivity: []string{"s"},
		},
		{
			name:         "two scenarios at once: each event names its own",
			feature:      "Feature: f\n  Scenario: one\n    Given passes\n  Scenario: two\n    Given passes\n",
			concurrency:  2,
			reports:      true,
			wantActivity: []string{"one", "two"},
		},
		{
			name:    "an initializer that never reports: no such event",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"0s step 0 PASSED",
				"0s finished s PASSED",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				start := time.Now()
				feature := newFeature(t, "f.feature", tt.feature)
				monitor, events := recordEvents()
				s := suiteOf(t, feature)
				s.Monitor = monitor
				s.Concurrency = max(tt.concurrency, 1)
				planned := map[string]string{}
				for _, p := range feature.Pickles {
					planned[p.Name] = service.Scenario{Source: feature.Source, Pickle: p}.Location()
				}

				// Act
				err := newSuiteRunner(zap.NewNop(), noopTracer, activitySteps(tt.reports)).Run(t.Context(), s)

				// Assert
				require.NoError(t, err)
				got := events()
				if tt.wantEvents != nil {
					assert.Equal(t, tt.wantEvents, describeAll(start, got))
				}
				var reported []string
				for _, changed := range activityChangedIn(got) {
					reported = append(reported, changed.Scenario.Name)
					assert.Equal(t, planned[changed.Scenario.Name], changed.Scenario.Location(), "found in the plan by its location")
					assert.Equal(t, feature.Source, changed.Scenario.Source)
					assert.Equal(t, activityOn(changed.Scenario.Name), changed.Activity)
				}
				assert.ElementsMatch(t, tt.wantActivity, reported)
			})
		})
	}
}

func TestClassifyOutcome(t *testing.T) {
	undefinedA := fmt.Errorf("%w: a", godog.ErrUndefined)
	tests := []struct {
		name        string
		err         error
		undefined   string
		timedOut    bool
		cancelled   bool
		wantOutcome service.Outcome
		wantReason  service.OutcomeReason
		wantErr     error
		wantMsg     string
	}{
		{
			name:        "no error passes",
			wantOutcome: service.OutcomePassed,
			wantReason:  "",
		},
		{
			name:        "an undefined step names the step",
			err:         undefinedA,
			undefined:   "a",
			wantOutcome: service.OutcomeErrored,
			wantReason:  service.OutcomeReasonUndefined,
			wantErr:     service.ErrNotImplemented,
			wantMsg:     `executor: step not implemented: "a"`,
		},
		{
			name:        "an undefined step keeps the errors joined to it",
			err:         fmt.Errorf("after scenario hook failed: %w", errors.Join(errHook, undefinedA)),
			undefined:   "a",
			wantOutcome: service.OutcomeErrored,
			wantReason:  service.OutcomeReasonUndefined,
			wantErr:     errHook,
			wantMsg:     "executor: step not implemented: \"a\"\nafter scenario hook failed: hook failed\nstep is undefined: a",
		},
		{
			name:        "undefined without the step's text",
			err:         godog.ErrUndefined,
			wantOutcome: service.OutcomeErrored,
			wantReason:  service.OutcomeReasonUndefined,
			wantErr:     godog.ErrUndefined,
			wantMsg:     "step is undefined",
		},
		{
			name:        "a pending step errors",
			err:         godog.ErrPending,
			wantOutcome: service.OutcomeErrored,
			wantReason:  "",
			wantErr:     godog.ErrPending,
			wantMsg:     "step implementation is pending",
		},
		{
			name:        "a setup error errors",
			err:         fmt.Errorf("%w: feature dir: %w", errSetup, errOpen),
			wantOutcome: service.OutcomeErrored,
			wantReason:  "",
			wantErr:     errOpen,
			wantMsg:     "executor: feature dir: permission denied",
		},
		{
			name:        "a cancelled run cancels",
			err:         fmt.Errorf("%w: %w", errSkipped, context.Canceled),
			wantOutcome: service.OutcomeCancelled,
			wantReason:  "",
			wantErr:     context.Canceled,
			wantMsg:     "executor: run cancelled: context canceled",
		},
		{
			name:        "a drained run skips, drained",
			err:         errDrained,
			wantOutcome: service.OutcomeSkipped,
			wantReason:  service.OutcomeReasonDrained,
			wantErr:     errDrained,
			wantMsg:     "executor: run drained",
		},
		{
			name:        "any other error fails",
			err:         errBoom,
			wantOutcome: service.OutcomeFailed,
			wantReason:  "",
			wantErr:     errBoom,
			wantMsg:     "boom",
		},
		{
			name:        "the scenario's own timeout fails it, timed out",
			err:         context.DeadlineExceeded,
			timedOut:    true,
			wantOutcome: service.OutcomeFailed,
			wantReason:  service.OutcomeReasonTimedOut,
			wantErr:     context.DeadlineExceeded,
			wantMsg:     "context deadline exceeded",
		},
		{
			name:        "a deadline that is not the scenario's own fails it, not timed out",
			err:         context.DeadlineExceeded,
			wantOutcome: service.OutcomeFailed,
			wantReason:  "",
			wantErr:     context.DeadlineExceeded,
			wantMsg:     "context deadline exceeded",
		},
		{
			name:        "a step that failed after the cancel cancels, with no reason",
			err:         errBoom,
			cancelled:   true,
			wantOutcome: service.OutcomeCancelled,
			wantReason:  "",
			wantErr:     errBoom,
			wantMsg:     "boom",
		},
		{
			name:        "a scenario never admitted cancels, with no reason",
			err:         skipped(context.Canceled),
			wantOutcome: service.OutcomeCancelled,
			wantReason:  "",
			wantErr:     context.Canceled,
			wantMsg:     "executor: run cancelled: context canceled",
		},
		{
			name:        "a drained scenario stays skipped, drained, under a cancel",
			err:         errDrained,
			cancelled:   true,
			wantOutcome: service.OutcomeSkipped,
			wantReason:  service.OutcomeReasonDrained,
			wantErr:     errDrained,
			wantMsg:     "executor: run drained",
		},
		{
			name:        "the cancel wins over an undefined step",
			err:         undefinedA,
			undefined:   "x",
			cancelled:   true,
			wantOutcome: service.OutcomeCancelled,
			wantReason:  "",
			wantErr:     godog.ErrUndefined,
			wantMsg:     "step is undefined: a",
		},
		{
			name:        "no error passes under a cancel",
			cancelled:   true,
			wantOutcome: service.OutcomePassed,
			wantReason:  "",
		},
		{
			name:        "the cancel wins over the scenario's own timeout",
			err:         errBoom,
			timedOut:    true,
			cancelled:   true,
			wantOutcome: service.OutcomeCancelled,
			wantReason:  "",
			wantErr:     errBoom,
			wantMsg:     "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := classifyOutcome(tt.err, tt.undefined, tt.timedOut, tt.cancelled)

			// Assert
			assert.Equal(t, tt.wantOutcome, got.Outcome)
			assert.Equal(t, tt.wantReason, got.Reason)
			if tt.wantErr == nil {
				assert.NoError(t, got.Err)
				return
			}
			assert.ErrorIs(t, got.Err, tt.wantErr)
			assert.ErrorContains(t, got.Err, tt.wantMsg)
		})
	}
}

func passingAndFailingSteps(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
	sc.Step(`^passes$`, func() error { return nil })
	sc.Step(`^fails$`, func() error { return errBoom })
	sc.Step(`^is pending$`, func() error { return godog.ErrPending })
}

// TestWithStartAndStepEventsDecoratorStepStatuses runs one scenario on the real suite runner
// and checks its steps' statuses and the step it stopped at.
func TestWithStartAndStepEventsDecoratorStepStatuses(t *testing.T) {
	tests := []struct {
		name         string
		feature      string
		wantStatuses []service.StepStatus
		wantStep     int
		wantErr      error
		wantMsg      string
		// wantStepErr and wantStepMsg are the error of the first step's StepFinishedEvent.
		wantStepErr error
		wantStepMsg string
	}{
		{
			name:         "every step passed",
			feature:      "Feature: f\n  Scenario: s\n    Given passes\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusPassed, service.StepStatusPassed},
			wantStep:     2,
		},
		{
			name:         "the steps after a failed step are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given fails\n    Then fails\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusFailed, service.StepStatusSkipped, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      errBoom,
			wantMsg:      "boom",
		},
		{
			name:         "the steps after an undefined step are skipped",
			feature:      "Feature: f\n  Scenario: s\n    Given is not defined\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusErrored, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      service.ErrNotImplemented,
			wantMsg:      `executor: step not implemented: "is not defined"`,
			wantStepErr:  service.ErrNotImplemented,
			wantStepMsg:  `executor: step not implemented: "is not defined"`,
		},
		{
			name:         "an undefined step is errored, its error naming its text",
			feature:      "Feature: f\n  Scenario: s\n    Given the project \"group/x\"\n",
			wantStatuses: []service.StepStatus{service.StepStatusErrored},
			wantStep:     1,
			wantErr:      service.ErrNotImplemented,
			wantMsg:      `executor: step not implemented: "the project \"group/x\""`,
			wantStepErr:  service.ErrNotImplemented,
			wantStepMsg:  `executor: step not implemented: "the project \"group/x\""`,
		},
		{
			name:         "a pending step is errored with godog's error",
			feature:      "Feature: f\n  Scenario: s\n    Given is pending\n    Then passes\n",
			wantStatuses: []service.StepStatus{service.StepStatusErrored, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      godog.ErrPending,
			wantMsg:      "step implementation is pending",
			wantStepErr:  godog.ErrPending,
			wantStepMsg:  "step implementation is pending",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			feature := newFeature(t, "f.feature", tt.feature)
			monitor, events := recordEvents()
			s := suiteOf(t, feature)
			s.Monitor = monitor

			// Act
			err := newSuiteRunner(zap.NewNop(), noopTracer, passingAndFailingSteps).Run(t.Context(), s)

			// Assert
			require.NoError(t, err)
			finished := stepsFinishedIn(events(), "s")
			statuses := make([]service.StepStatus, 0, len(finished))
			for _, f := range finished {
				statuses = append(statuses, f.Status)
			}
			assert.Equal(t, tt.wantStatuses, statuses)
			if tt.wantStepErr != nil {
				assert.ErrorIs(t, finished[0].Err, tt.wantStepErr)
				assert.EqualError(t, finished[0].Err, tt.wantStepMsg)
			}
			results := resultsOf(events())
			require.Len(t, results, 1)
			assert.Equal(t, tt.wantStep, results[0].Step)
			if tt.wantErr == nil {
				assert.NoError(t, results[0].Err)
				return
			}
			assert.ErrorIs(t, results[0].Err, tt.wantErr)
			assert.EqualError(t, results[0].Err, tt.wantMsg)
		})
	}
}

func stepsFinishedIn(events []service.Event, scenario string) []service.StepFinishedEvent {
	var finished []service.StepFinishedEvent
	for _, e := range events {
		if f, ok := e.(service.StepFinishedEvent); ok && f.Scenario.Name == scenario {
			finished = append(finished, f)
		}
	}
	return finished
}

// cancelSteps binds the steps of TestScenarioEventTrackerCancel. cancel ends the run: after
// the cleanup of the scenario "first" when cancelAfterFirst is set, and once a step waits for
// it otherwise.
func cancelSteps(cancel context.CancelFunc, cancelAfterFirst bool) service.ScenarioInitializer {
	return func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^passes$`, func() error { return nil })
		sc.Step(`^fails$`, func() error { return errBoom })
		sc.Step(`^waits for the cancel$`, func(ctx context.Context) error {
			cancel()
			<-ctx.Done()
			return ctx.Err()
		})
		sc.After(func(ctx context.Context, p *godog.Scenario, _ error) (context.Context, error) {
			if cancelAfterFirst && p.Name == "first" {
				cancel()
			}
			return ctx, nil
		})
	}
}

// TestScenarioEventTrackerCancel runs three scenarios at concurrency 1 and cancels the run
// during the first: the boundary is the first step that did not pass.
func TestScenarioEventTrackerCancel(t *testing.T) {
	tests := []struct {
		name             string
		firstStep        string
		cancelAfterFirst bool
		wantFirstSteps   []service.StepStatus
		wantOutcomes     map[string]service.Outcome
	}{
		{
			name:             "a step that failed before the cancel keeps the scenario failed, though it cleans up during it",
			firstStep:        "fails",
			cancelAfterFirst: true,
			wantFirstSteps:   []service.StepStatus{service.StepStatusFailed, service.StepStatusSkipped},
			wantOutcomes: map[string]service.Outcome{
				"first": service.OutcomeFailed, "second": service.OutcomeCancelled, "third": service.OutcomeCancelled,
			},
		},
		{
			name:           "a step the cancel interrupted is cancelled, and so is its scenario",
			firstStep:      "waits for the cancel",
			wantFirstSteps: []service.StepStatus{service.StepStatusCancelled, service.StepStatusSkipped},
			wantOutcomes: map[string]service.Outcome{
				"first": service.OutcomeCancelled, "second": service.OutcomeCancelled, "third": service.OutcomeCancelled,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			feature := newFeature(t, "f.feature", "Feature: f\n"+
				"  Scenario: first\n    Given "+tt.firstStep+"\n    Then passes\n"+
				"  Scenario: second\n    Given passes\n"+
				"  Scenario: third\n    Given passes\n")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			monitor, events := recordEvents()
			s := suiteOf(t, feature)
			s.Monitor, s.Admission, s.Concurrency = monitor, ctx, 1

			// Act
			err := newSuiteRunner(zap.NewNop(), noopTracer, cancelSteps(cancel, tt.cancelAfterFirst)).Run(ctx, s)

			// Assert
			require.NoError(t, err)
			got := events()
			var firstSteps []service.StepStatus
			for _, f := range stepsFinishedIn(got, "first") {
				firstSteps = append(firstSteps, f.Status)
			}
			assert.Equal(t, tt.wantFirstSteps, firstSteps)
			outcomes := map[string]service.Outcome{}
			for _, r := range resultsOf(got) {
				outcomes[r.Scenario.Name] = r.Outcome
			}
			assert.Equal(t, tt.wantOutcomes, outcomes)
			var started []string
			for _, e := range got {
				if e, ok := e.(service.ScenarioStartedEvent); ok {
					started = append(started, e.Scenario.Name)
				}
			}
			assert.Equal(t, []string{"first"}, started, "a scenario not started when cancelled never starts")
		})
	}
}
