package app

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

func TestCommandOf(t *testing.T) {
	tests := []struct {
		name string
		path string
		set  bool
		want string
	}{
		{name: "the recorded command path", path: "sauron run", set: true, want: "sauron run"},
		{name: "sauron without one", want: "sauron"},
		{name: "sauron for an empty path", set: true, want: "sauron"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx := t.Context()
			if tt.set {
				ctx = WithCommand(ctx, tt.path)
			}

			// Act
			got := commandOf(ctx)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStartCommandSpan(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus codes.Code
	}{
		{name: "a command that succeeds", wantStatus: codes.Unset},
		{name: "a command that fails", err: errors.New("one or more feature files did not pass"), wantStatus: codes.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			recorder := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			ctx := WithCommand(t.Context(), "sauron run")

			// Act
			spanCtx, span := startCommandSpan(ctx, tp.Tracer(""))
			telemetry.End(span, tt.err)

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "sauron run", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.True(t, span.SpanContext().Equal(spans[0].SpanContext()))
			assert.NotEqual(t, ctx, spanCtx, "calls made with the returned context nest under the span")
		})
	}
}
