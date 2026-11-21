package cmd

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestCommandOf(t *testing.T) {
	tests := []struct {
		name string
		path string
		set  bool
		want string
	}{
		{name: "the recorded command path", path: "hecate run", set: true, want: "hecate run"},
		{name: "hecate without one", want: "hecate"},
		{name: "hecate for an empty path", set: true, want: "hecate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx := t.Context()
			if tt.set {
				ctx = withCommand(ctx, tt.path)
			}

			// Act
			got := commandOf(ctx)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStartCommand(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus codes.Code
	}{
		{name: "a command that succeeds", wantStatus: codes.Unset},
		{name: "a command that fails", err: errors.New("one or more units did not pass"), wantStatus: codes.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			recorder := tracetest.NewSpanRecorder()
			previous := otel.GetTracerProvider()
			otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
			t.Cleanup(func() { otel.SetTracerProvider(previous) })
			ctx := withCommand(t.Context(), "hecate run")

			// Act
			spanCtx, span := startCommand(ctx)
			endCommand(span, tt.err)

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "hecate run", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.True(t, span.SpanContext().Equal(spans[0].SpanContext()))
			assert.NotEqual(t, ctx, spanCtx, "calls made with the returned context nest under the span")
		})
	}
}
