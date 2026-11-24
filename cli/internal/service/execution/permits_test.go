package execution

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

	"github.com/delfimarime/sauron/cli/internal/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/service/mock"
)

// TestPermitPerGroupHeldForTheSuite checks a group holds one permit through every scenario and
// hook of its suite, and gives it back after.
func TestPermitPerGroupHeldForTheSuite(t *testing.T) {
	// Arrange
	limit := bulkhead.New[any](1)
	s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n"))
	s.Permits = permitPerGroup{limit}
	var held []bool
	initializer := func(_ service.FeatureDir, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
			held = append(held, !limit.TryAcquirePermit())
			return ctx, nil
		})
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			held = append(held, !limit.TryAcquirePermit())
			return ctx, nil
		})
	}

	// Act
	err := newSuiteRunner(zap.NewNop(), initializer).Run(t.Context(), s)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []bool{true, true, true, true}, held, "held in every hook of both scenarios")
	assert.True(t, limit.TryAcquirePermit(), "given back after the suite")
}

// TestPermitPerGroupCancelledWhileWaiting cancels the run while the group waits for the permit
// the test holds: every scenario is skipped without a hook, and no permit is given back.
func TestPermitPerGroupCancelledWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		limit := bulkhead.New[any](1)
		require.NoError(t, limit.AcquirePermit(t.Context()))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(time.Hour)
			cancel()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n"))
		s.Permits = permitPerGroup{limit}
		logs, hooks := &MockBasedLogs{}, &servicemock.MockBasedScenarioInitializer{}
		allow(logs, hooks)
		s.Logs = logs
		monitor, events := recordEvents()
		s.Monitor = monitor
		s.Admission = ctx

		// Act
		err := newSuiteRunner(zap.NewNop(), hooks.Initialize).Run(ctx, s)

		// Assert
		results := resultsOf(events())
		require.NoError(t, err)
		hooks.AssertNotCalled(t, "BeforeScenario", mock.Anything, mock.Anything)
		logs.AssertNotCalled(t, "Open", mock.Anything)
		require.Len(t, results, 2)
		for _, got := range results {
			assert.Equal(t, service.OutcomeSkipped, got.Outcome, got.Scenario.Name)
			assert.ErrorIs(t, got.Err, context.Canceled)
		}
		limit.ReleasePermit()
		assert.True(t, limit.TryAcquirePermit())
	})
}

// TestPermitHeldUntilCleanup checks a scenario holds its permit from its first hook until its
// last cleanup, and gives it back after.
func TestPermitHeldUntilCleanup(t *testing.T) {
	// Arrange
	limit := bulkhead.New[any](1)
	s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
	s.Permits = newPermitPerScenario(limit)
	var held []bool
	initializer := func(_ service.FeatureDir, sc *godog.ScenarioContext) {
		sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
			held = append(held, !limit.TryAcquirePermit())
			return ctx, nil
		})
		sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
			held = append(held, !limit.TryAcquirePermit())
			return ctx, nil
		})
	}

	// Act
	err := newSuiteRunner(zap.NewNop(), initializer).Run(t.Context(), s)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []bool{true, true}, held, "held in the first and the last hook")
	assert.True(t, limit.TryAcquirePermit(), "given back after the scenario")
}

// TestPermitTakenBeforeDeadline waits two hours for the permit, with a one-hour timeout: the
// scenario's deadline starts once it has its permit.
func TestPermitTakenBeforeDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		limit := bulkhead.New[any](1)
		require.NoError(t, limit.AcquirePermit(t.Context()))
		go func() {
			time.Sleep(2 * time.Hour)
			limit.ReleasePermit()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Permits, s.Timeout = newPermitPerScenario(limit), time.Hour
		var expired []bool
		initializer := func(_ service.FeatureDir, sc *godog.ScenarioContext) {
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				_, bounded := ctx.Deadline()
				expired = append(expired, !bounded || ctx.Err() != nil)
				return ctx, nil
			})
		}

		// Act
		err := newSuiteRunner(zap.NewNop(), initializer).Run(t.Context(), s)

		// Assert
		require.NoError(t, err)
		assert.Equal(t, []bool{false}, expired, "the scenario starts with its whole timeout")
	})
}

// TestPermitCancelledWhileWaiting cancels the run while the scenario waits for the permit the
// test holds: the scenario is skipped and gives back no permit, so the test's own release
// does not block.
func TestPermitCancelledWhileWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		limit := bulkhead.New[any](1)
		require.NoError(t, limit.AcquirePermit(t.Context()))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(time.Hour)
			cancel()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Permits = newPermitPerScenario(limit)
		monitor, events := recordEvents()
		s.Monitor = monitor
		s.Admission = ctx

		// Act
		err := newSuiteRunner(zap.NewNop(), func(service.FeatureDir, *godog.ScenarioContext) {}).Run(ctx, s)

		// Assert
		results := resultsOf(events())
		require.NoError(t, err)
		require.Len(t, results, 1)
		want{name: "one", outcome: service.OutcomeSkipped, errs: []error{errSkipped, context.Canceled}}.assert(t, results[0])
		limit.ReleasePermit()
		assert.True(t, limit.TryAcquirePermit())
	})
}

// TestPermitGivenBackAfterAHookPanics has a cleanup hook panic: godog does not recover it
// at a concurrency of 1, so the scenario's last hook never runs and the suite gives the
// permit back itself.
func TestPermitGivenBackAfterAHookPanics(t *testing.T) {
	// Arrange
	limit := bulkhead.New[any](1)
	s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
	s.Permits = newPermitPerScenario(limit)
	initializer := func(_ service.FeatureDir, sc *godog.ScenarioContext) {
		sc.After(func(context.Context, *godog.Scenario, error) (context.Context, error) { panic(errBoom) })
	}

	// Act
	execute := func() { _ = newSuiteRunner(zap.NewNop(), initializer).Run(t.Context(), s) }

	// Assert
	assert.PanicsWithValue(t, errBoom, execute)
	assert.True(t, limit.TryAcquirePermit(), "given back though the scenario never finished")
}

// TestPermitCancelledWhileWaitingOpensNoLog cancels the run while the scenario waits for a
// permit: it opens no log, so it leaves no file saying a step failed that never ran.
func TestPermitCancelledWhileWaitingOpensNoLog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		limit := bulkhead.New[any](1)
		require.NoError(t, limit.AcquirePermit(t.Context()))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(time.Hour)
			cancel()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Permits = newPermitPerScenario(limit)
		logs, hooks := &MockBasedLogs{}, &servicemock.MockBasedScenarioInitializer{}
		allow(logs, hooks)
		s.Logs = logs
		monitor, events := recordEvents()
		s.Monitor = monitor
		s.Admission = ctx

		// Act
		err := newSuiteRunner(zap.NewNop(), hooks.Initialize).Run(ctx, s)

		// Assert
		results := resultsOf(events())
		require.NoError(t, err)
		require.Len(t, results, 1)
		want{name: "one", outcome: service.OutcomeSkipped, errs: []error{errSkipped, context.Canceled}}.assert(t, results[0])
		logs.AssertNotCalled(t, "Open", mock.Anything)
	})
}

// TestPermitCancelledWhileWaitingStillRunsHooks cancels the run while the scenario waits for
// a permit: the integration's hooks still run, the first with the cancelled ctx, and make the scenario's
// folder, no step runs, and the folder is removed with the run.
func TestPermitCancelledWhileWaitingStillRunsHooks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		limit := bulkhead.New[any](1)
		require.NoError(t, limit.AcquirePermit(t.Context()))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go func() {
			time.Sleep(time.Hour)
			cancel()
		}()
		s := suiteOf(t, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
		s.Permits = newPermitPerScenario(limit)
		var made, cleaned, stepped bool
		var madeErr, hookErr error
		initializer := func(dir service.FeatureDir, sc *godog.ScenarioContext) {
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
		monitor, events := recordEvents()
		s.Monitor = monitor
		s.Admission = ctx

		// Act
		err := newSuiteRunner(zap.NewNop(), initializer).Run(ctx, s)

		// Assert
		results := resultsOf(events())
		require.NoError(t, err)
		require.Len(t, results, 1)
		want{name: "one", outcome: service.OutcomeSkipped, errs: []error{errSkipped, context.Canceled}}.assert(t, results[0])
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

// TestPermitPerScenarioAcquirePermit checks a scenario waits for its permit within the suite's
// admission, and that one no longer admitted takes no permit, even a free one.
func TestPermitPerScenarioAcquirePermit(t *testing.T) {
	tests := []struct {
		name     string
		full     bool
		end      error
		wantErr  error
		wantMsg  string
		wantHeld int64
	}{
		{name: "an admitted scenario takes a free permit", wantHeld: 1},
		{name: "a drained scenario takes no permit, though one is free", end: errDrained, wantErr: errDrained, wantMsg: "executor: run drained"},
		{name: "a scenario waiting when the run is cancelled takes none", full: true, end: context.Canceled, wantErr: context.Canceled, wantMsg: "context canceled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				limit := bulkhead.New[any](1)
				if tt.full {
					require.NoError(t, limit.AcquirePermit(t.Context()))
				}
				admission, end := context.WithCancelCause(t.Context())
				defer end(nil)
				permits := newPermitPerScenario(limit)
				_, err := permits.holdForSuite(admission)
				require.NoError(t, err)
				switch {
				case tt.end != nil && tt.full:
					go func() {
						time.Sleep(time.Minute)
						end(tt.end)
					}()
				case tt.end != nil:
					end(tt.end)
				}

				// Act
				err = permits.AcquirePermit(t.Context())

				// Assert
				assert.Equal(t, tt.wantHeld, permits.held.Load())
				assert.Equal(t, !tt.full && tt.wantHeld == 0, limit.TryAcquirePermit(), "a permit is free")
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
					assert.EqualError(t, err, tt.wantMsg)
					return
				}
				require.NoError(t, err)
			})
		})
	}
}
