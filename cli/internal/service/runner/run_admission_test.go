package runner

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestRunAdmissionAdmit(t *testing.T) {
	nothing := func(func(), func()) {}
	tests := []struct {
		name string
		// before runs before admit, during once it returned; each closes the drain and cancels
		// the run's context as it likes.
		before, during func(closeDrain, cancel func())
		// wantEndedAtOnce is whether the admission has ended when admit returns.
		wantEndedAtOnce bool
		wantEvents      []string
		// wantCause is the admission's cause before stopAdmitting.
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
					got []service.Event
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
					submit: newAppPondPool().Go,
					publish: func(e service.Event) {
						mu.Lock()
						defer mu.Unlock()
						got = append(got, e)
					},
					drain: drain,
				}
				tt.before(closeDrain, cancel)

				// Act
				admission, stopAdmitting, err := a.admit(ctx)
				require.NoError(t, err)
				endedAtOnce := admission.Err() != nil
				// Holding mu blocks the watcher in publish, before it stops the admission, until
				// both have fired: what during does, the watcher sees at once.
				mu.Lock()
				tt.during(closeDrain, cancel)
				mu.Unlock()
				synctest.Wait()
				announced, cause := events(), context.Cause(admission)
				stopAdmitting()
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
		var got []service.Event
		a := &runAdmission{
			submit:  func(func()) error { return pond.ErrPoolStopped },
			publish: func(e service.Event) { got = append(got, e) },
			drain:   make(chan struct{}),
		}

		// Act
		admission, stopAdmitting, err := a.admit(t.Context())
		synctest.Wait()

		// Assert
		require.ErrorIs(t, err, pond.ErrPoolStopped)
		require.Error(t, admission.Err(), "a refused watcher ends the admission")
		assert.Nil(t, stopAdmitting)
		assert.Empty(t, got)
	})
}
