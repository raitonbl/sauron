package execution

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	"github.com/failsafe-go/failsafe-go/bulkhead"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/service"
)

var stepStatusNames = map[service.StepStatus]string{
	service.StepStatusPassed:    "passed",
	service.StepStatusFailed:    "failed",
	service.StepStatusSkipped:   "skipped",
	service.StepStatusUndefined: "undefined",
	service.StepStatusPending:   "pending",
}

// describe is an event as the tracker's tests compare it: when it came, after start, and
// what it says. A step's error shows only as present or not.
func describe(start time.Time, e service.Event) string {
	switch e := e.(type) {
	case service.ScenarioWaiting:
		return fmt.Sprintf("%s waiting %s", e.At.Sub(start), e.Scenario.Name)
	case service.ScenarioStarted:
		return fmt.Sprintf("%s started %s", e.At.Sub(start), e.Scenario.Name)
	case service.StepStarted:
		return fmt.Sprintf("%s step %d started", e.At.Sub(start), e.Index)
	case service.StepFinished:
		text := fmt.Sprintf("%s step %d %s", e.At.Sub(start), e.Index, stepStatusNames[e.Status])
		if e.Err != nil {
			text += " (error)"
		}
		return text
	case service.ScenarioFinished:
		return fmt.Sprintf("%s finished %s %s", e.At.Sub(start), e.Result.Scenario.Name, e.Result.Outcome)
	default:
		return fmt.Sprintf("unexpected %T", e)
	}
}

// trackerSteps binds the steps the tracker's features use, and fails the setup with setupErr
// and the cleanup with cleanupErr.
func trackerSteps(setupErr, cleanupErr error) service.ScenarioInitializer {
	return func(_ service.FeatureDir, sc *godog.ScenarioContext) {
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

func perScenario(limit concurrencyLimit) permitPolicy { return newPermitPerScenario(limit) }

func perGroup(limit concurrencyLimit) permitPolicy { return permitPerGroup{limit} }

// TestScenarioEventTrackerEvents runs one scenario in a bubble, on the real suite runner, and
// pins the events its monitor receives and the result its ScenarioFinished carries. A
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
		permits    func(concurrencyLimit) permitPolicy
		timeout    time.Duration
		setupErr   error
		cleanupErr error
		setup      func(limit bulkhead.Bulkhead[any], cancel context.CancelFunc)
		wantEvents []string
		wantResult wantResult
		wantErr    error
		wantMsg    string
	}{
		{
			name:    "passed",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			permits: perScenario,
			wantEvents: []string{
				"0s waiting s",
				"0s started s",
				"0s step 0 started",
				"3s step 0 passed",
				"3s finished s passed",
			},
			wantResult: wantResult{outcome: service.OutcomePassed, reason: service.OutcomeReasonNone, step: 1, stepStatus: service.StepStatusPassed, duration: 3 * time.Second},
		},
		{
			name:    "failed: the steps after the failing one are skipped",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n    When fails\n    Then passes\n",
			permits: perScenario,
			wantEvents: []string{
				"0s waiting s",
				"0s started s",
				"0s step 0 started",
				"3s step 0 passed",
				"3s step 1 started",
				"3s step 1 failed (error)",
				"3s step 2 started",
				"3s step 2 skipped",
				"3s finished s failed",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed, reason: service.OutcomeReasonNone, step: 2, stepStatus: service.StepStatusFailed, duration: 3 * time.Second},
			wantErr:    errBoom,
			wantMsg:    "boom",
		},
		{
			name:    "undefined",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n    When is not defined\n    Then passes\n",
			permits: perScenario,
			wantEvents: []string{
				"0s waiting s",
				"0s started s",
				"0s step 0 started",
				"3s step 0 passed",
				"3s step 1 started",
				"3s step 1 undefined (error)",
				"3s step 2 started",
				"3s step 2 skipped",
				"3s finished s errored",
			},
			wantResult: wantResult{outcome: service.OutcomeErrored, reason: service.OutcomeReasonUndefined, step: 2, stepStatus: service.StepStatusUndefined, duration: 3 * time.Second},
			wantErr:    service.ErrNotImplemented,
			wantMsg:    `executor: step not implemented: "is not defined"`,
		},
		{
			name:    "pending: errored at the pending step",
			feature: "Feature: f\n  Scenario: s\n    Given is pending\n    Then passes\n",
			permits: perScenario,
			wantEvents: []string{
				"0s waiting s",
				"0s started s",
				"0s step 0 started",
				"0s step 0 pending (error)",
				"0s step 1 started",
				"0s step 1 skipped",
				"0s finished s errored",
			},
			wantResult: wantResult{outcome: service.OutcomeErrored, reason: service.OutcomeReasonNone, step: 1, stepStatus: service.StepStatusPending},
			wantErr:    godog.ErrPending,
			wantMsg:    "step implementation is pending",
		},
		{
			name:       "stepless: finished without starting",
			feature:    "Feature: f\n  Scenario: s\n",
			permits:    perScenario,
			wantEvents: []string{"0s finished s errored"},
			wantResult: wantResult{outcome: service.OutcomeErrored, reason: service.OutcomeReasonNoSteps},
			wantErr:    errNoSteps,
			wantMsg:    `executor: scenario has no steps: "s"`,
		},
		{
			name:       "skipped before init: the run was cancelled before the scenario",
			feature:    "Feature: f\n  Scenario: s\n    Given passes\n",
			permits:    perScenario,
			setup:      func(_ bulkhead.Bulkhead[any], cancel context.CancelFunc) { cancel() },
			wantEvents: []string{"0s finished s skipped"},
			wantResult: wantResult{outcome: service.OutcomeSkipped, reason: service.OutcomeReasonCancelled},
			wantErr:    context.Canceled,
			wantMsg:    "executor: run cancelled: context canceled",
		},
		{
			name:    "cancelled while waiting for a permit: finished without starting",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			permits: perScenario,
			setup: func(limit bulkhead.Bulkhead[any], cancel context.CancelFunc) {
				_ = limit.TryAcquirePermit()
				go func() {
					time.Sleep(time.Hour)
					cancel()
				}()
			},
			wantEvents: []string{
				"0s waiting s",
				"1h0m0s finished s skipped",
			},
			wantResult: wantResult{outcome: service.OutcomeSkipped, reason: service.OutcomeReasonCancelled},
			wantErr:    context.Canceled,
			wantMsg:    "executor: run cancelled: context canceled",
		},
		{
			name:    "the wait for a permit is not part of the duration",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			permits: perScenario,
			setup: func(limit bulkhead.Bulkhead[any], _ context.CancelFunc) {
				_ = limit.TryAcquirePermit()
				go func() {
					time.Sleep(time.Hour)
					limit.ReleasePermit()
				}()
			},
			wantEvents: []string{
				"0s waiting s",
				"1h0m0s started s",
				"1h0m0s step 0 started",
				"1h0m3s step 0 passed",
				"1h0m3s finished s passed",
			},
			wantResult: wantResult{outcome: service.OutcomePassed, reason: service.OutcomeReasonNone, step: 1, stepStatus: service.StepStatusPassed, duration: 3 * time.Second},
		},
		{
			name:    "a group's scenario sends no ScenarioWaiting",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			permits: perGroup,
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"3s step 0 passed",
				"3s finished s passed",
			},
			wantResult: wantResult{outcome: service.OutcomePassed, reason: service.OutcomeReasonNone, step: 1, stepStatus: service.StepStatusPassed, duration: 3 * time.Second},
		},
		{
			name:    "timed out",
			feature: "Feature: f\n  Scenario: s\n    Given waits for the deadline\n    Then passes\n",
			permits: perScenario,
			timeout: time.Hour,
			wantEvents: []string{
				"0s waiting s",
				"0s started s",
				"0s step 0 started",
				"1h0m0s step 0 failed (error)",
				"1h0m0s step 1 started",
				"1h0m0s step 1 skipped",
				"1h0m0s finished s failed",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed, reason: service.OutcomeReasonTimedOut, step: 1, stepStatus: service.StepStatusFailed, duration: time.Hour},
			wantErr:    context.DeadlineExceeded,
			wantMsg:    "context deadline exceeded",
		},
		{
			name:     "setup failed: no step ran, so every step is skipped and none is the one it stopped at",
			feature:  "Feature: f\n  Scenario: s\n    Given passes\n    Then passes\n",
			permits:  perScenario,
			setupErr: errHook,
			wantEvents: []string{
				"0s waiting s",
				"0s started s",
				"0s step 0 started",
				"0s step 0 skipped",
				"0s step 1 started",
				"0s step 1 skipped",
				"0s finished s failed",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed, reason: service.OutcomeReasonNone},
			wantErr:    errHook,
			wantMsg:    "hook failed",
		},
		{
			name:       "cleanup failed: finished after the cleanup, with its error, at a step that passed",
			feature:    "Feature: f\n  Scenario: s\n    Given passes\n",
			permits:    perScenario,
			cleanupErr: errHook,
			wantEvents: []string{
				"0s waiting s",
				"0s started s",
				"0s step 0 started",
				"3s step 0 passed",
				"3s finished s failed",
			},
			wantResult: wantResult{outcome: service.OutcomeFailed, reason: service.OutcomeReasonNone, step: 1, stepStatus: service.StepStatusPassed, duration: 3 * time.Second},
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
				limit := bulkhead.New[any](1)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tt.setup != nil {
					tt.setup(limit, cancel)
				}
				monitor, events := recordEvents()
				s := suiteOf(t, feature)
				s.Permits, s.Timeout, s.Monitor = tt.permits(limit), tt.timeout, monitor
				s.Admission = ctx

				// Act
				err := newSuiteRunner(zap.NewNop(), noopTracer, trackerSteps(tt.setupErr, tt.cleanupErr)).Run(ctx, s)

				// Assert
				require.NoError(t, err)
				got := events()
				described := make([]string, 0, len(got))
				for _, e := range got {
					described = append(described, describe(start, e))
				}
				assert.Equal(t, tt.wantEvents, described)
				require.NotEmpty(t, got)
				finished, ok := got[len(got)-1].(service.ScenarioFinished)
				require.True(t, ok, "the last event is the scenario's ScenarioFinished")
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

func TestClassifyOutcome(t *testing.T) {
	undefinedA := fmt.Errorf("%w: a", godog.ErrUndefined)
	tests := []struct {
		name        string
		err         error
		undefined   string
		timedOut    bool
		wantOutcome service.Outcome
		wantReason  service.OutcomeReason
		wantErr     error
		wantMsg     string
	}{
		{
			name:        "no error passes",
			wantOutcome: service.OutcomePassed,
			wantReason:  service.OutcomeReasonNone,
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
			wantReason:  service.OutcomeReasonNone,
			wantErr:     godog.ErrPending,
			wantMsg:     "step implementation is pending",
		},
		{
			name:        "a setup error errors",
			err:         fmt.Errorf("%w: feature dir: %w", errSetup, errOpen),
			wantOutcome: service.OutcomeErrored,
			wantReason:  service.OutcomeReasonNone,
			wantErr:     errOpen,
			wantMsg:     "executor: feature dir: permission denied",
		},
		{
			name:        "a cancelled run skips",
			err:         fmt.Errorf("%w: %w", errSkipped, context.Canceled),
			wantOutcome: service.OutcomeSkipped,
			wantReason:  service.OutcomeReasonCancelled,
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
			wantReason:  service.OutcomeReasonNone,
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
			wantReason:  service.OutcomeReasonNone,
			wantErr:     context.DeadlineExceeded,
			wantMsg:     "context deadline exceeded",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := classifyOutcome(tt.err, tt.undefined, tt.timedOut)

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

func passingAndFailingSteps(_ service.FeatureDir, sc *godog.ScenarioContext) {
	sc.Step(`^passes$`, func() error { return nil })
	sc.Step(`^fails$`, func() error { return errBoom })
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
			wantStatuses: []service.StepStatus{service.StepStatusUndefined, service.StepStatusSkipped},
			wantStep:     1,
			wantErr:      service.ErrNotImplemented,
			wantMsg:      `executor: step not implemented: "is not defined"`,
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
			var statuses []service.StepStatus
			for _, e := range events() {
				if finished, ok := e.(service.StepFinished); ok {
					statuses = append(statuses, finished.Status)
				}
			}
			assert.Equal(t, tt.wantStatuses, statuses)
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
