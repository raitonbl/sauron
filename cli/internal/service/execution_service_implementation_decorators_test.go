package service

import (
	"context"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	"github.com/failsafe-go/failsafe-go/bulkhead"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/integration"
)

// TestSlotHeldUntilCleanup checks a scenario holds its slot from its first hook until its
// last cleanup, and gives it back after.
func TestSlotHeldUntilCleanup(t *testing.T) {
	// Arrange
	slots := bulkhead.New[any](1)
	s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
	s.Slot = newScenarioSlot(slots)
	var held []bool
	initializer := func(_ integration.FeatureDir, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
			held = append(held, !slots.TryAcquirePermit())
			return ctx, nil
		})
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			held = append(held, !slots.TryAcquirePermit())
			return ctx, nil
		})
	}

	// Act
	_, err := newExecutor(zap.NewNop(), initializer).Execute(t.Context(), s)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []bool{true, true}, held, "held in the first and the last hook")
	assert.True(t, slots.TryAcquirePermit(), "given back after the scenario")
}

// TestSlotTakenBeforeDeadline waits two hours for the slot, with a one-hour timeout: the
// scenario's deadline starts once it has its slot.
func TestSlotTakenBeforeDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		slots := bulkhead.New[any](1)
		require.NoError(t, slots.AcquirePermit(t.Context()))
		go func() {
			time.Sleep(2 * time.Hour)
			slots.ReleasePermit()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Slot, s.Timeout = newScenarioSlot(slots), time.Hour
		var expired []bool
		initializer := func(_ integration.FeatureDir, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				_, bounded := ctx.Deadline()
				expired = append(expired, !bounded || ctx.Err() != nil)
				return ctx, nil
			})
		}

		// Act
		_, err := newExecutor(zap.NewNop(), initializer).Execute(t.Context(), s)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []bool{false}, expired, "the scenario starts with its whole timeout")
	})
}

// TestSlotCancelledWhileWaiting cancels the run while the scenario waits for the slot the
// test holds: the scenario is skipped and gives back no slot, so the test's own release
// does not block.
func TestSlotCancelledWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		slots := bulkhead.New[any](1)
		require.NoError(t, slots.AcquirePermit(t.Context()))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(time.Hour)
			cancel()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Slot = newScenarioSlot(slots)

		// Act
		report, err := newExecutor(zap.NewNop(), func(integration.FeatureDir, *godog.ScenarioContext) {}).Execute(ctx, s)

		// Assert
		require.NoError(t, err)
		require.Len(t, report.Scenarios, 1)
		want{name: "one", outcome: OutcomeSkipped, errs: []error{errSkipped, context.Canceled}}.assert(t, report.Scenarios[0])
		slots.ReleasePermit()
		assert.True(t, slots.TryAcquirePermit())
	})
}

// TestSlotGivenBackAfterAHookPanics has a cleanup hook panic: godog does not recover it
// at a concurrency of 1, so the scenario's last hook never runs and the suite gives the
// slot back itself.
func TestSlotGivenBackAfterAHookPanics(t *testing.T) {
	// Arrange
	slots := bulkhead.New[any](1)
	s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
	s.Slot = newScenarioSlot(slots)
	initializer := func(_ integration.FeatureDir, sc *godog.ScenarioContext) {
		sc.After(func(context.Context, *godog.Scenario, error) (context.Context, error) { panic(errBoom) })
	}

	// Act
	execute := func() { _, _ = newExecutor(zap.NewNop(), initializer).Execute(t.Context(), s) }

	// Assert
	assert.PanicsWithValue(t, errBoom, execute)
	assert.True(t, slots.TryAcquirePermit(), "given back though the scenario never finished")
}

// TestSlotCancelledWhileWaitingOpensNoLog cancels the run while the scenario waits for a
// slot: it opens no log, so it leaves no file saying a step failed that never ran.
func TestSlotCancelledWhileWaitingOpensNoLog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		slots := bulkhead.New[any](1)
		require.NoError(t, slots.AcquirePermit(t.Context()))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(time.Hour)
			cancel()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Slot = newScenarioSlot(slots)
		logs, hooks := &MockBasedLogs{}, &MockBasedInitializer{}
		allow(logs, hooks)
		s.Logs = logs

		// Act
		report, err := newExecutor(zap.NewNop(), hooks.Initialize).Execute(ctx, s)

		// Assert
		require.NoError(t, err)
		require.Len(t, report.Scenarios, 1)
		want{name: "one", outcome: OutcomeSkipped, errs: []error{errSkipped, context.Canceled}}.assert(t, report.Scenarios[0])
		logs.AssertNotCalled(t, "Open", mock.Anything)
	})
}

// TestSlotCancelledWhileWaitingStillRunsHooks cancels the run while the scenario waits for
// a slot: the integration's hooks still run, the first with the cancelled ctx, and make the scenario's
// folder, no step runs, and the folder is removed with the run.
func TestSlotCancelledWhileWaitingStillRunsHooks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		slots := bulkhead.New[any](1)
		require.NoError(t, slots.AcquirePermit(t.Context()))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(time.Hour)
			cancel()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Slot = newScenarioSlot(slots)
		var made, cleaned, stepped bool
		var madeErr, hookErr error
		initializer := func(dir integration.FeatureDir, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
				_, madeErr = dir(p.Uri)
				hookErr = ctx.Err()
				made = true
				return ctx, nil
			})
			sc.Step(`^a$`, func() { stepped = true })
			sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
				cleaned = true
				return ctx, nil
			})
		}

		// Act
		report, err := newExecutor(zap.NewNop(), initializer).Execute(ctx, s)

		// Assert
		require.NoError(t, err)
		require.Len(t, report.Scenarios, 1)
		want{name: "one", outcome: OutcomeSkipped, errs: []error{errSkipped, context.Canceled}}.assert(t, report.Scenarios[0])
		assert.True(t, made, "the folder hook ran")
		require.NoError(t, madeErr)
		assert.True(t, cleaned, "the cleanup hook ran")
		assert.ErrorIs(t, hookErr, context.Canceled, "with the run's ctx cancelled")
		assert.False(t, stepped, "no step ran")
		left, readErr := os.ReadDir(s.Root)
		require.NoError(t, readErr)
		assert.Empty(t, left, "no folder is left")
	})
}
