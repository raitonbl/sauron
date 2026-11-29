package runner

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestRunEventPublisherStarted(t *testing.T) {
	started := service.RunStartedEvent{RunID: "01J0000000000000000000000", Name: "smoke", Path: "/plans/smoke"}
	tests := []struct {
		name string
		// files gives the publisher's telemetry files, on a router that notes its Open in calls.
		files func(router *MockBasedTraceFileRouter, root string, calls *[]string) *telemetryFiles
		want  []string
	}{
		{
			name:  "no report: the event alone",
			files: func(*MockBasedTraceFileRouter, string, *[]string) *telemetryFiles { return nil },
			want:  []string{"RunStartedEvent"},
		},
		{
			name: "a report: the run's files open first",
			files: func(router *MockBasedTraceFileRouter, root string, calls *[]string) *telemetryFiles {
				router.On("Open", "", root).Run(func(mock.Arguments) { *calls = append(*calls, "open") }).Return(nil).Once()
				return newTelemetryFiles(router, root, nil)
			},
			want: []string{"open", "RunStartedEvent"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var (
				calls []string
				got   []service.Event
			)
			router := &MockBasedTraceFileRouter{}
			l := &runEventPublisher{
				publish: func(e service.Event) {
					calls = append(calls, "RunStartedEvent")
					got = append(got, e)
				},
				files: tt.files(router, t.TempDir(), &calls),
			}

			// Act
			l.started(started)

			// Assert
			assert.Equal(t, tt.want, calls)
			assert.Equal(t, []service.Event{started}, got)
			router.AssertExpectations(t)
		})
	}
}

func TestRunEventPublisherFinished(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "the run failed", err: errBoom},
		{name: "the run passed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got []service.Event
			l := &runEventPublisher{publish: func(e service.Event) { got = append(got, e) }}

			// Act
			l.finished(tt.err)

			// Assert
			require.Len(t, got, 1)
			finished, ok := got[0].(service.RunFinishedEvent)
			require.True(t, ok, "got %T", got[0])
			assert.Equal(t, tt.err, finished.Err)
			assert.False(t, finished.At.IsZero())
		})
	}
}

func TestRunEventPublisherAdmit(t *testing.T) {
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
				l := &runEventPublisher{
					publish: func(e service.Event) {
						mu.Lock()
						defer mu.Unlock()
						got = append(got, e)
					},
					drain: drain,
				}
				tt.before(closeDrain, cancel)

				// Act
				admission, stopAdmitting := l.admit(ctx)
				endedAtOnce := admission.Err() != nil
				tt.during(closeDrain, cancel)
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
