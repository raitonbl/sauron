package runner

import (
	"testing"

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
