package runner

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func TestRunAdmissionAdmit(t *testing.T) {
	nothing := func(func(), func()) {}
	tests := []struct {
		name string
		// Run in turn: before ahead of admit, during once it returned.
		before, during  func(closeDrain, cancel func())
		wantEndedAtOnce bool
		wantEvents      []string
		// The admission's cause before stopAdmitting.
		wantCause error
	}{
		{
			name:   "a drain closed before the run starts",
			before: func(closeDrain, _ func()) { closeDrain() }, during: nothing,
			wantEndedAtOnce: true, wantEvents: []string{"RunDrainingEvent"}, wantCause: errDrained,
		},
		{
			name:   "drain",
			before: nothing, during: func(closeDrain, _ func()) { closeDrain() },
			wantEvents: []string{"RunDrainingEvent"}, wantCause: errDrained,
		},
		{
			name:   "cancel",
			before: nothing, during: func(_, cancel func()) { cancel() },
			wantEvents: []string{"RunCancellingEvent"}, wantCause: context.Canceled,
		},
		{
			name:   "drain and cancel seen at once",
			before: nothing, during: func(closeDrain, cancel func()) { closeDrain(); cancel() },
			wantEvents: []string{"RunDrainingEvent", "RunCancellingEvent"}, wantCause: context.Canceled,
		},
		{
			name:   "a drain closed before the run starts, then cancel",
			before: func(closeDrain, _ func()) { closeDrain() }, during: func(_, cancel func()) { cancel() },
			wantEndedAtOnce: true, wantEvents: []string{"RunDrainingEvent", "RunCancellingEvent"}, wantCause: errDrained,
		},
		{
			name:   "drained and cancelled twice",
			before: nothing, during: func(closeDrain, cancel func()) { closeDrain(); cancel(); closeDrain(); cancel() },
			wantEvents: []string{"RunDrainingEvent", "RunCancellingEvent"}, wantCause: context.Canceled,
		},
		{name: "neither", before: nothing, during: nothing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				var (
					mu  sync.Mutex
					got []model.Event
				)
				events := func() []string {
					mu.Lock()
					defer mu.Unlock()
					return runAnnouncements(got)
				}
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				drain := make(chan struct{})
				closeDrain := sync.OnceFunc(func() { close(drain) })
				a := &runAdmission{
					submitToAppPondPool: newAppPondPool().Go,
					publish: func(e model.Event) {
						mu.Lock()
						defer mu.Unlock()
						got = append(got, e)
					},
					drain: drain,
				}
				tt.before(closeDrain, cancel)

				// Act
				admission, err := a.admit(ctx)
				require.NoError(t, err)
				endedAtOnce := admission.Err() != nil
				// Holding mu blocks the watcher in publish, before it stops the admission, until
				// both have fired: what during does, the watcher sees at once.
				mu.Lock()
				tt.during(closeDrain, cancel)
				mu.Unlock()
				synctest.Wait()
				announced, cause := events(), context.Cause(admission)
				a.stopAdmitting()
				stopped := events()
				closeDrain()
				cancel()
				synctest.Wait()

				// Assert
				assert.Equal(t, tt.wantEndedAtOnce, endedAtOnce)
				assert.Equal(t, tt.wantEvents, announced)
				assert.ErrorIs(t, cause, tt.wantCause)
				assert.Equal(t, tt.wantEvents, stopped, "stopAdmitting announces nothing already announced")
				require.Error(t, admission.Err(), "stopAdmitting ends the admission")
				assert.Equal(t, tt.wantEvents, events(), "nothing is published after stopAdmitting returned")
			})
		})
	}
}

func TestRunAdmissionAdmitRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var got []model.Event
		a := &runAdmission{
			submitToAppPondPool: func(func()) error { return pond.ErrPoolStopped },
			publish:             func(e model.Event) { got = append(got, e) },
			drain:               make(chan struct{}),
		}

		// Act
		admission, err := a.admit(t.Context())
		a.stopAdmitting()
		synctest.Wait()

		// Assert
		require.ErrorIs(t, err, pond.ErrPoolStopped)
		require.Error(t, admission.Err(), "a refused watcher ends the admission")
		assert.Empty(t, got)
	})
}
