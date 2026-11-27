package telemetry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestBroadcastingSpanProcessor(t *testing.T) {
	// Arrange
	file, remote := tracetest.NewSpanRecorder(), tracetest.NewSpanRecorder()
	relay := relayInto(broadcastingSpanProcessor{file, remote})

	// Act
	err := relay(t.Context(), relayedSpan("plugin-op"))

	// Assert
	require.NoError(t, err)
	for _, recorder := range []*tracetest.SpanRecorder{file, remote} {
		require.Len(t, recorder.Ended(), 1)
		assert.Equal(t, "plugin-op", recorder.Ended()[0].Name())
	}
}
