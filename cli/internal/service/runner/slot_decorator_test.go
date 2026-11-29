package runner

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

// TestTakeSlot runs each case in a bubble, where synctest.Wait lets a waiting takeSlot reach its
// select and a released worker exit.
func TestTakeSlot(t *testing.T) {
	// holdAndAbandon holds the one slot of slots, ends admission with cause while a second
	// takeSlot waits for it, then gives the first back; it returns the second's error.
	holdAndAbandon := func(t *testing.T, slots pond.Pool, cause error) error {
		t.Helper()
		release, err := (&slotDecorator{admission: t.Context(), slots: slots}).takeSlot()
		require.NoError(t, err)
		admission, end := context.WithCancelCause(t.Context())
		waited := make(chan error, 1)
		go func() {
			_, err := (&slotDecorator{admission: admission, slots: slots}).takeSlot()
			waited <- err
		}()
		synctest.Wait()
		end(cause)
		err = <-waited
		release()
		synctest.Wait()
		return err
	}
	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{
			name: "a free slot is held until released",
			run: func(t *testing.T) {
				// Arrange
				slots := pond.NewPool(1)

				// Act
				release, err := (&slotDecorator{admission: t.Context(), slots: slots}).takeSlot()

				// Assert
				require.NoError(t, err)
				require.NotNil(t, release)
				assert.Equal(t, int64(1), slots.RunningWorkers())
				release()
				synctest.Wait()
				assert.Zero(t, slots.RunningWorkers())
			},
		},
		{
			name: "drained while waiting: the abandoned task gives its worker back as soon as it runs",
			run: func(t *testing.T) {
				// Arrange
				slots := pond.NewPool(1)

				// Act
				err := holdAndAbandon(t, slots, errDrained)

				// Assert
				require.ErrorIs(t, err, errDrained)
				assert.Zero(t, slots.RunningWorkers())
				release, err := (&slotDecorator{admission: t.Context(), slots: slots}).takeSlot()
				require.NoError(t, err, "the slot is free again")
				release()
			},
		},
		{
			name: "cancelled while waiting: skipped as cancelled",
			run: func(t *testing.T) {
				// Arrange
				slots := pond.NewPool(1)

				// Act
				err := holdAndAbandon(t, slots, context.Canceled)

				// Assert
				require.ErrorIs(t, err, errSkipped)
				require.ErrorIs(t, err, context.Canceled)
				assert.Zero(t, slots.RunningWorkers())
			},
		},
		{
			name: "an admission already ended submits nothing",
			run: func(t *testing.T) {
				// Arrange
				slots := pond.NewPool(1)
				admission, end := context.WithCancelCause(t.Context())
				end(errDrained)

				// Act
				release, err := (&slotDecorator{admission: admission, slots: slots}).takeSlot()

				// Assert
				require.ErrorIs(t, err, errDrained)
				assert.Nil(t, release)
				assert.Zero(t, slots.SubmittedTasks())
			},
		},
		{
			name: "a stopped pool is a setup error",
			run: func(t *testing.T) {
				// Arrange
				stopped, stop := context.WithCancel(t.Context())
				stop()
				slots := pond.NewPool(1, pond.WithContext(stopped))

				// Act
				_, err := (&slotDecorator{admission: t.Context(), slots: slots}).takeSlot()

				// Assert
				require.ErrorIs(t, err, errSetup)
				require.ErrorIs(t, err, pond.ErrPoolStopped)
			},
		},
		{
			name: "a subpool waits for its parent's worker that another subpool holds",
			run: func(t *testing.T) {
				// Arrange
				root := pond.NewPool(1)
				first, second := root.NewSubpool(1), root.NewSubpool(1)
				releaseFirst, err := (&slotDecorator{admission: t.Context(), slots: first}).takeSlot()
				require.NoError(t, err)
				var taken atomic.Bool
				done := make(chan struct{})

				// Act
				go func() {
					defer close(done)
					release, err := (&slotDecorator{admission: t.Context(), slots: second}).takeSlot()
					if assert.NoError(t, err) {
						taken.Store(true)
						release()
					}
				}()
				synctest.Wait()

				// Assert
				assert.False(t, taken.Load(), "blocked while the other subpool holds the root")
				releaseFirst()
				<-done
				assert.True(t, taken.Load())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, tt.run)
		})
	}
}

// slotEventsOf describes, in order, the started and finished events of events.
func slotEventsOf(events []service.Event) []string {
	var got []string
	for _, e := range events {
		switch e := e.(type) {
		case service.ScenarioStartedEvent:
			got = append(got, "started "+e.Scenario.Name)
		case service.StepStartedEvent:
			got = append(got, "step "+e.Scenario.Name)
		case service.ScenarioFinishedEvent:
			got = append(got, fmt.Sprintf("finished %s %s%s", e.Result.Scenario.Name, e.Result.Outcome, reasonNames[e.Result.Reason]))
		}
	}
	return got
}

func TestWithSlotDecorator(t *testing.T) {
	t.Run("a free slot is held from before the start until the cleanup ends", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			publish, events := recordEvents()
			s := suiteOn(t, publish, newFeature(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n"))
			s.Slots = pond.NewPool(1)
			var duringStep, duringCleanup int64
			hooks := &servicemock.MockBasedScenarioInitializer{}
			hooks.On("BeforeStep", mock.Anything, "a").Run(func(mock.Arguments) { duringStep = s.Slots.RunningWorkers() }).Return(nil).Once()
			hooks.On("AfterScenario", mock.Anything, "one", mock.Anything).Run(func(mock.Arguments) { duringCleanup = s.Slots.RunningWorkers() }).Return(nil).Once()
			allow(hooks)
			initializer := func(dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
				hooks.Initialize(dir, report, sc)
				sc.Step(`^a$`, func() error { return nil })
			}

			// Act
			err := newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer).Run(t.Context(), s)

			// Assert
			require.NoError(t, err)
			synctest.Wait()
			assert.Equal(t, []string{"started one", "step one", "finished one PASSED"}, slotEventsOf(events()))
			assert.Equal(t, int64(1), duringStep, "held while the step runs")
			assert.Equal(t, int64(1), duringCleanup, "held while the cleanup runs")
			assert.Zero(t, s.Slots.RunningWorkers(), "given back after the scenario")
		})
	})

	two := "Feature: a\n  Scenario: one\n    Given blocks\n  Scenario: two\n    Given blocks\n"

	t.Run("one slot for two scenarios: the second starts after the first finished", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			publish, events := recordEvents()
			s := suiteOn(t, publish, newFeature(t, "a.feature", two))
			s.Concurrency, s.Slots = 2, pond.NewPool(1)
			unblock := make(chan struct{})
			initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
				sc.Step(`^blocks$`, func() error { <-unblock; return nil })
			}
			ran := make(chan error, 1)

			// Act
			go func() { ran <- newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer).Run(t.Context(), s) }()
			synctest.Wait()
			whileBlocked := events()
			close(unblock)
			err := <-ran

			// Assert
			require.NoError(t, err)
			assert.Len(t, startedOf(whileBlocked), 1, "one scenario started while the slot is held")
			got := slotEventsOf(events())
			require.Len(t, got, 6)
			assert.Contains(t, got[2], "finished", "the second starts after the first finished: %v", got)
			assert.Contains(t, got[3], "started", "the second starts after the first finished: %v", got)
		})
	})

	t.Run("drained while waiting: skipped without a start, a step or a binding", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			publish, events := recordEvents()
			s := suiteOn(t, publish, newFeature(t, "a.feature", two))
			admission, drain := context.WithCancelCause(t.Context())
			s.Concurrency, s.Slots, s.Admission = 2, pond.NewPool(1), admission
			var bound atomic.Int32
			initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
				bound.Add(1)
				sc.Step(`^blocks$`, func() error {
					time.Sleep(time.Second)
					drain(errDrained)
					return nil
				})
			}

			// Act
			err := newGodogSuiteRunner(zap.NewNop(), noopTracer, initializer).Run(t.Context(), s)

			// Assert
			require.NoError(t, err)
			started := startedOf(events())
			require.Len(t, started, 1, "the waiting scenario never started")
			ran, waited := started[0].Scenario.Name, "one"
			if ran == "one" {
				waited = "two"
			}
			assert.ElementsMatch(t, []string{"started " + ran, "step " + ran, "finished " + ran + " PASSED", "finished " + waited + " SKIPPED DRAINED"}, slotEventsOf(events()))
			assert.Equal(t, int32(1), bound.Load(), "the initializer bound nothing for the waiting scenario")
		})
	})
}

func startedOf(events []service.Event) []service.ScenarioStartedEvent {
	var started []service.ScenarioStartedEvent
	for _, e := range events {
		if e, ok := e.(service.ScenarioStartedEvent); ok {
			started = append(started, e)
		}
	}
	return started
}
