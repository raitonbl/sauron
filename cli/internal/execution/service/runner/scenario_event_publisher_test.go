package runner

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

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// An event as the tables compare it: when it came, after start, and what it says; a step's error shows only as present or not.
func describe(start time.Time, e model.Event) string {
	switch e := e.(type) {
	case model.ScenarioStartedEvent:
		return fmt.Sprintf("%s started %s", e.At.Sub(start), e.Scenario.Name)
	case model.StepStartedEvent:
		return fmt.Sprintf("%s step %d started", e.At.Sub(start), e.Index)
	case model.StepFinishedEvent:
		text := fmt.Sprintf("%s step %d %s", e.At.Sub(start), e.Index, e.Status)
		if e.Err != nil {
			text += " (error)"
		}
		return text
	case model.ScenarioFinishedEvent:
		return fmt.Sprintf("%s finished %s %s", e.At.Sub(start), e.Result.Scenario.Name, e.Result.Outcome)
	case model.ScenarioEngineActivityChangedEvent:
		return fmt.Sprintf("%s activity %s on %s", e.At.Sub(start), e.Scenario.Name, e.Activity.Branch)
	default:
		return fmt.Sprintf("unexpected %T", e)
	}
}

func describeAll(start time.Time, events []model.Event) []string {
	events = withoutGroupsAndFeatures(events)
	described := make([]string, 0, len(events))
	for _, e := range events {
		described = append(described, describe(start, e))
	}
	return described
}

// Fails the setup with setupErr and the cleanup with cleanupErr.
func hookSteps(setupErr, cleanupErr error) service.ScenarioInitializer {
	return func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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

// A passing step takes three seconds.
func TestScenarioEventPublisherEvents(t *testing.T) {
	type wantResult struct {
		outcome    model.Outcome
		reason     model.OutcomeReason
		step       int
		stepStatus model.StepStatus
		duration   time.Duration
	}
	tests := []struct {
		name       string
		feature    string
		timeout    time.Duration
		setupErr   error
		cleanupErr error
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
			wantResult: wantResult{outcome: model.OutcomePassed, step: 1, stepStatus: model.StepStatusPassed, duration: 3 * time.Second},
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
			wantResult: wantResult{outcome: model.OutcomeFailed, step: 2, stepStatus: model.StepStatusFailed, duration: 3 * time.Second},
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
			wantResult: wantResult{outcome: model.OutcomeErrored, reason: model.OutcomeReasonUndefined, step: 2, stepStatus: model.StepStatusErrored, duration: 3 * time.Second},
			wantErr:    errNotImplemented,
			wantMsg:    `runner: step not implemented: "is not defined"`,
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
			wantResult: wantResult{outcome: model.OutcomeErrored, step: 1, stepStatus: model.StepStatusErrored},
			wantErr:    godog.ErrPending,
			wantMsg:    "step implementation is pending",
		},
		{
			name:       "stepless: finished without starting",
			feature:    "Feature: f\n  Scenario: s\n",
			wantEvents: []string{"0s finished s ERRORED"},
			wantResult: wantResult{outcome: model.OutcomeErrored, reason: model.OutcomeReasonNoSteps},
			wantErr:    errNoSteps,
			wantMsg:    `runner: scenario has no steps: "s"`,
		},
		{
			name:       "stepless: skipped like the others when the run was cancelled before it",
			feature:    "Feature: f\n  Scenario: s\n",
			cancelled:  true,
			wantEvents: []string{"0s finished s CANCELLED"},
			wantResult: wantResult{outcome: model.OutcomeCancelled},
			wantErr:    context.Canceled,
			wantMsg:    "runner: run cancelled: context canceled",
		},
		{
			name:       "skipped before init: the run was cancelled before the scenario",
			feature:    "Feature: f\n  Scenario: s\n    Given passes\n",
			cancelled:  true,
			wantEvents: []string{"0s finished s CANCELLED"},
			wantResult: wantResult{outcome: model.OutcomeCancelled},
			wantErr:    context.Canceled,
			wantMsg:    "runner: run cancelled: context canceled",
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
			wantResult: wantResult{outcome: model.OutcomeFailed, reason: model.OutcomeReasonTimedOut, step: 1, stepStatus: model.StepStatusFailed, duration: time.Hour},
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
			wantResult: wantResult{outcome: model.OutcomeFailed},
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
			wantResult: wantResult{outcome: model.OutcomeFailed, step: 1, stepStatus: model.StepStatusPassed, duration: 3 * time.Second},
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
				publish, events := recordEvents()
				s := suiteOn(t, publish, feature)
				s.Timeout = tt.timeout
				s.Admission = ctx

				// Act
				err := newGodogSuiteRunner(zap.NewNop(), noopTracer, hookSteps(tt.setupErr, tt.cleanupErr)).Run(ctx, s)

				// Assert
				require.NoError(t, err)
				got := withoutGroupsAndFeatures(events())
				assert.Equal(t, tt.wantEvents, describeAll(start, got))
				require.NotEmpty(t, got)
				finished, ok := got[len(got)-1].(model.ScenarioFinishedEvent)
				require.True(t, ok, "the last event is the scenario's ScenarioFinishedEvent")
				result := finished.Result
				assert.Equal(t, feature.Source, result.Scenario.Source)
				assert.Equal(t, tt.wantResult, wantResult{outcome: result.Outcome, reason: result.Reason, step: result.LastStepNumber, stepStatus: result.LastStepStatus, duration: result.Duration})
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

func TestClassifyOutcome(t *testing.T) {
	undefinedA := fmt.Errorf("%w: a", godog.ErrUndefined)
	tests := []struct {
		name        string
		err         error
		undefined   string
		timedOut    bool
		cancelled   bool
		wantOutcome model.Outcome
		wantReason  model.OutcomeReason
		wantErr     error
		wantMsg     string
	}{
		{
			name:        "no error passes",
			wantOutcome: model.OutcomePassed,
			wantReason:  "",
		},
		{
			name:        "an undefined step names the step",
			err:         undefinedA,
			undefined:   "a",
			wantOutcome: model.OutcomeErrored,
			wantReason:  model.OutcomeReasonUndefined,
			wantErr:     errNotImplemented,
			wantMsg:     `runner: step not implemented: "a"`,
		},
		{
			name:        "an undefined step keeps the errors joined to it",
			err:         fmt.Errorf("after scenario hook failed: %w", errors.Join(errHook, undefinedA)),
			undefined:   "a",
			wantOutcome: model.OutcomeErrored,
			wantReason:  model.OutcomeReasonUndefined,
			wantErr:     errHook,
			wantMsg:     "runner: step not implemented: \"a\"\nafter scenario hook failed: hook failed\nstep is undefined: a",
		},
		{
			name:        "undefined without the step's text",
			err:         godog.ErrUndefined,
			wantOutcome: model.OutcomeErrored,
			wantReason:  model.OutcomeReasonUndefined,
			wantErr:     godog.ErrUndefined,
			wantMsg:     "step is undefined",
		},
		{
			name:        "a pending step errors",
			err:         godog.ErrPending,
			wantOutcome: model.OutcomeErrored,
			wantReason:  "",
			wantErr:     godog.ErrPending,
			wantMsg:     "step implementation is pending",
		},
		{
			name:        "a setup error errors",
			err:         fmt.Errorf("%w: feature dir: %w", errSetup, errOpen),
			wantOutcome: model.OutcomeErrored,
			wantReason:  "",
			wantErr:     errOpen,
			wantMsg:     "runner: feature dir: permission denied",
		},
		{
			name:        "a cancelled run cancels",
			err:         fmt.Errorf("%w: %w", errRunCancelled, context.Canceled),
			wantOutcome: model.OutcomeCancelled,
			wantReason:  "",
			wantErr:     context.Canceled,
			wantMsg:     "runner: run cancelled: context canceled",
		},
		{
			name:        "a drained run skips, drained",
			err:         errDrained,
			wantOutcome: model.OutcomeSkipped,
			wantReason:  model.OutcomeReasonDrained,
			wantErr:     errDrained,
			wantMsg:     "runner: run drained",
		},
		{
			name:        "any other error fails",
			err:         errBoom,
			wantOutcome: model.OutcomeFailed,
			wantReason:  "",
			wantErr:     errBoom,
			wantMsg:     "boom",
		},
		{
			name:        "the scenario's own timeout fails it, timed out",
			err:         context.DeadlineExceeded,
			timedOut:    true,
			wantOutcome: model.OutcomeFailed,
			wantReason:  model.OutcomeReasonTimedOut,
			wantErr:     context.DeadlineExceeded,
			wantMsg:     "context deadline exceeded",
		},
		{
			name:        "a deadline that is not the scenario's own fails it, not timed out",
			err:         context.DeadlineExceeded,
			wantOutcome: model.OutcomeFailed,
			wantReason:  "",
			wantErr:     context.DeadlineExceeded,
			wantMsg:     "context deadline exceeded",
		},
		{
			name:        "a step that failed after the cancel cancels, with no reason",
			err:         errBoom,
			cancelled:   true,
			wantOutcome: model.OutcomeCancelled,
			wantReason:  "",
			wantErr:     errBoom,
			wantMsg:     "boom",
		},
		{
			name:        "a scenario never admitted cancels, with no reason",
			err:         admissionEndedError(context.Canceled),
			wantOutcome: model.OutcomeCancelled,
			wantReason:  "",
			wantErr:     context.Canceled,
			wantMsg:     "runner: run cancelled: context canceled",
		},
		{
			name:        "a drained scenario stays skipped, drained, under a cancel",
			err:         errDrained,
			cancelled:   true,
			wantOutcome: model.OutcomeSkipped,
			wantReason:  model.OutcomeReasonDrained,
			wantErr:     errDrained,
			wantMsg:     "runner: run drained",
		},
		{
			name:        "the cancel wins over an undefined step",
			err:         undefinedA,
			undefined:   "x",
			cancelled:   true,
			wantOutcome: model.OutcomeCancelled,
			wantReason:  "",
			wantErr:     godog.ErrUndefined,
			wantMsg:     "step is undefined: a",
		},
		{
			name:        "no error passes under a cancel",
			cancelled:   true,
			wantOutcome: model.OutcomePassed,
			wantReason:  "",
		},
		{
			name:        "the cancel wins over the scenario's own timeout",
			err:         errBoom,
			timedOut:    true,
			cancelled:   true,
			wantOutcome: model.OutcomeCancelled,
			wantReason:  "",
			wantErr:     errBoom,
			wantMsg:     "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := (&scenarioEventPublisher{}).classifyOutcome(tt.err, tt.undefined, tt.timedOut, tt.cancelled)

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

// cancel ends the run: after the cleanup of the scenario "first" when cancelAfterFirst is set,
// and once a step waits for it otherwise.
func cancelSteps(cancel context.CancelFunc, cancelAfterFirst bool) service.ScenarioInitializer {
	return func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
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

// The boundary is the first step that did not pass.
func TestScenarioEventPublisherCancel(t *testing.T) {
	tests := []struct {
		name             string
		firstStep        string
		cancelAfterFirst bool
		wantFirstSteps   []model.StepStatus
		wantOutcomes     map[string]model.Outcome
	}{
		{
			name:             "a step that failed before the cancel keeps the scenario failed, though it cleans up during it",
			firstStep:        "fails",
			cancelAfterFirst: true,
			wantFirstSteps:   []model.StepStatus{model.StepStatusFailed, model.StepStatusSkipped},
			wantOutcomes: map[string]model.Outcome{
				"first": model.OutcomeFailed, "second": model.OutcomeCancelled, "third": model.OutcomeCancelled,
			},
		},
		{
			name:           "a step the cancel interrupted is cancelled, and so is its scenario",
			firstStep:      "waits for the cancel",
			wantFirstSteps: []model.StepStatus{model.StepStatusCancelled, model.StepStatusSkipped},
			wantOutcomes: map[string]model.Outcome{
				"first": model.OutcomeCancelled, "second": model.OutcomeCancelled, "third": model.OutcomeCancelled,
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
			publish, events := recordEvents()
			s := suiteOn(t, publish, feature)
			s.Admission, s.Concurrency = ctx, 1

			// Act
			err := newGodogSuiteRunner(zap.NewNop(), noopTracer, cancelSteps(cancel, tt.cancelAfterFirst)).Run(ctx, s)

			// Assert
			require.NoError(t, err)
			got := events()
			var firstSteps []model.StepStatus
			for _, f := range stepsFinishedIn(got, "first") {
				firstSteps = append(firstSteps, f.Status)
			}
			assert.Equal(t, tt.wantFirstSteps, firstSteps)
			outcomes := map[string]model.Outcome{}
			for _, r := range resultsOf(got) {
				outcomes[r.Scenario.Name] = r.Outcome
			}
			assert.Equal(t, tt.wantOutcomes, outcomes)
			var started []string
			for _, e := range got {
				if e, ok := e.(model.ScenarioStartedEvent); ok {
					started = append(started, e.Scenario.Name)
				}
			}
			assert.Equal(t, []string{"first"}, started, "a scenario not started when cancelled never starts")
		})
	}
}

func TestScenarioEventPublisherFinishStepless(t *testing.T) {
	tests := []struct {
		name        string
		end         func(cancel context.CancelCauseFunc)
		wantOutcome model.Outcome
		wantReason  model.OutcomeReason
		wantErr     error
		wantMsg     string
	}{
		{
			name:        "the admission is live: errored, it has no steps",
			end:         func(context.CancelCauseFunc) {},
			wantOutcome: model.OutcomeErrored,
			wantReason:  model.OutcomeReasonNoSteps,
			wantErr:     errNoSteps,
			wantMsg:     `runner: scenario has no steps: "Empty"`,
		},
		{
			name:        "the admission ended with the drain: skipped",
			end:         func(cancel context.CancelCauseFunc) { cancel(errDrained) },
			wantOutcome: model.OutcomeSkipped,
			wantReason:  model.OutcomeReasonDrained,
			wantErr:     errDrained,
			wantMsg:     "runner: run drained",
		},
		{
			name:        "the admission was cancelled: cancelled",
			end:         func(cancel context.CancelCauseFunc) { cancel(nil) },
			wantOutcome: model.OutcomeCancelled,
			wantErr:     errRunCancelled,
			wantMsg:     "runner: run cancelled: context canceled",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			feature := newFeature(t, "f.feature", "Feature: f\n  Scenario: Empty\n")
			features := []model.FeatureFile{feature}
			_, planned := featuresAndScenariosOf(features)
			publish, events := recordEvents()
			l := &scenarioEventPublisher{featurePublisher: newFeatureEventPublisher(publish, planned), runCtx: t.Context()}
			admission, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			tt.end(cancel)
			scenario := model.SourcedPickle{Source: feature.Source, Pickle: feature.Pickles[0]}

			// Act
			l.finishStepless(scenario, admission)

			// Assert
			got := events()
			require.Len(t, got, 2)
			finished, ok := got[0].(model.ScenarioFinishedEvent)
			require.True(t, ok, "the first event is the scenario's ScenarioFinishedEvent")
			assert.Equal(t, scenario, finished.Result.Scenario)
			assert.Equal(t, tt.wantOutcome, finished.Result.Outcome)
			assert.Equal(t, tt.wantReason, finished.Result.Reason)
			require.ErrorIs(t, finished.Result.Err, tt.wantErr)
			assert.EqualError(t, finished.Result.Err, tt.wantMsg)
			assert.Equal(t, model.FeatureFinishedEvent{FeatureID: planned[0].FeatureID, At: finished.At}, got[1],
				"the feature finishes without having started")
			assert.Zero(t, l.finishedCount.Load(), "godog did not run it")
		})
	}
}
