package service

import (
	"context"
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

// TestGroupSlotHeldForTheSuite checks a group holds one slot through every scenario and
// hook of its suite, and gives it back after.
func TestGroupSlotHeldForTheSuite(t *testing.T) {
	// Arrange
	slots := bulkhead.New[any](1)
	s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n"))
	s.Slot = groupSlot{slots}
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
	assert.Equal(t, []bool{true, true, true, true}, held, "held in every hook of both scenarios")
	assert.True(t, slots.TryAcquirePermit(), "given back after the suite")
}

// TestGroupSlotCancelledWhileWaiting cancels the run while the group waits for the slot
// the test holds: every scenario is skipped without a hook, and no slot is given back.
func TestGroupSlotCancelledWhileWaiting(t *testing.T) {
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
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n"))
		s.Slot = groupSlot{slots}
		logs, hooks := &MockBasedLogs{}, &MockBasedInitializer{}
		allow(logs, hooks)
		s.Logs = logs

		// Act
		report, err := newExecutor(zap.NewNop(), hooks.Initialize).Execute(ctx, s)

		// Assert
		require.NoError(t, err)
		hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, mock.Anything)
		logs.AssertNotCalled(t, "Open", mock.Anything)
		require.Len(t, report.Scenarios, 2)
		for _, got := range report.Scenarios {
			assert.Equal(t, OutcomeSkipped, got.Outcome, got.Scenario.Name)
			assert.ErrorIs(t, got.Err, context.Canceled)
		}
		slots.ReleasePermit()
		assert.True(t, slots.TryAcquirePermit())
	})
}
