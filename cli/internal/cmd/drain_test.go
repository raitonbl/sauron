package cmd

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
)

func TestDrainWhileRunning(t *testing.T) {
	isRunning := func(d *drain) bool { return d != nil && d.running.Load() }
	withFlag := func(closed <-chan struct{}, flag *atomic.Bool) *drain {
		return &drain{closed: closed, termDrains: flag}
	}
	closedStop := func(closed <-chan struct{}) <-chan struct{} { return closed }
	tests := []struct {
		name              string
		newDrain          func(closed <-chan struct{}, flag *atomic.Bool) *drain
		sigterm           bool
		runErr            error
		wantStop          func(closed <-chan struct{}) <-chan struct{}
		wantFlagDuring    bool
		wantRunningDuring bool
	}{
		{
			name:     "no drain",
			newDrain: func(<-chan struct{}, *atomic.Bool) *drain { return nil },
			sigterm:  true,
			wantStop: func(<-chan struct{}) <-chan struct{} { return nil },
		},
		{
			name:              "sigterm sets the flag only during run",
			newDrain:          withFlag,
			sigterm:           true,
			wantStop:          closedStop,
			wantFlagDuring:    true,
			wantRunningDuring: true,
		},
		{
			name:              "run never sets the flag",
			newDrain:          withFlag,
			wantStop:          closedStop,
			wantRunningDuring: true,
		},
		{
			name:              "a nil flag with sigterm",
			newDrain:          func(closed <-chan struct{}, _ *atomic.Bool) *drain { return &drain{closed: closed} },
			sigterm:           true,
			wantStop:          closedStop,
			wantRunningDuring: true,
		},
		{
			name:              "the run's error is returned",
			newDrain:          withFlag,
			runErr:            errors.New("boom"),
			wantStop:          closedStop,
			wantRunningDuring: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			closed := make(chan struct{})
			var flag atomic.Bool
			d := tt.newDrain(closed, &flag)
			var gotStop <-chan struct{}
			var gotFlag, gotRunning bool
			run := func(stop <-chan struct{}) error {
				gotStop, gotFlag, gotRunning = stop, flag.Load(), isRunning(d)
				return tt.runErr
			}

			// Act
			err := d.whileRunning(tt.sigterm, run)

			// Assert
			assert.Equal(t, tt.runErr, err)
			assert.Equal(t, tt.wantStop(closed), gotStop)
			assert.Equal(t, tt.wantFlagDuring, gotFlag)
			assert.Equal(t, tt.wantRunningDuring, gotRunning)
			assert.False(t, flag.Load())
			assert.False(t, isRunning(d))
		})
	}
}

func TestDrainCancelOutsideRuns(t *testing.T) {
	withDrain := func(closed <-chan struct{}) *drain { return &drain{closed: closed} }
	tests := []struct {
		name      string
		newDrain  func(closed <-chan struct{}) *drain
		act       func(d *drain, closeDrain func(), cancel context.CancelFunc)
		wantCause error
	}{
		{
			name:      "no drain: the ctx ends only with its parent",
			newDrain:  func(<-chan struct{}) *drain { return nil },
			act:       func(_ *drain, _ func(), cancel context.CancelFunc) { cancel() },
			wantCause: context.Canceled,
		},
		{
			name:     "a drain closed outside a run cancels",
			newDrain: withDrain,
			act: func(_ *drain, closeDrain func(), _ context.CancelFunc) {
				closeDrain()
				synctest.Wait()
			},
			wantCause: context.Canceled,
		},
		{
			name:     "a drain closed during a run does not cancel",
			newDrain: withDrain,
			act: func(d *drain, closeDrain func(), _ context.CancelFunc) {
				d.running.Store(true)
				closeDrain()
				synctest.Wait()
			},
		},
		{
			name:     "the watcher ends with the ctx",
			newDrain: withDrain,
			act: func(_ *drain, _ func(), cancel context.CancelFunc) {
				cancel()
				synctest.Wait()
			},
			wantCause: context.Canceled,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				closed := make(chan struct{})
				d := tt.newDrain(closed)
				parent, cancel := context.WithCancel(t.Context())
				defer cancel()
				got := d.cancelOutsideRuns(parent)

				// Act
				tt.act(d, func() { close(closed) }, cancel)

				// Assert
				assert.Equal(t, tt.wantCause, context.Cause(got))
			})
		})
	}
}
