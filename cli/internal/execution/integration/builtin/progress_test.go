package builtin

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
)

func TestWatchProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		core, logs := observer.New(zapcore.DebugLevel)
		traceID, _ := trace.TraceIDFromHex("0af7651916cd43dd8448eb211c80319c")
		spanID, _ := trace.SpanIDFromHex("b7ad6b7169203331")
		ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: spanID}))
		ctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		probes := 0
		probe := func(context.Context) (int, error) {
			if probes++; probes < 2 {
				return probes, watch.NotYet("no workflow found yet")
			}
			return probes, nil
		}

		// Act
		_, err := watch.Until(ctx, probe, watchProgress(zap.New(core), "gitlab"))

		// Assert
		require.NoError(t, err)
		require.Equal(t, 1, logs.Len())
		entry := logs.All()[0]
		assert.Equal(t, zapcore.DebugLevel, entry.Level)
		assert.Equal(t, map[string]any{
			extension.ProgressKey: "Waiting for gitlab: no workflow found yet", extension.AttemptKey: int64(1),
			"trace.id": traceID.String(), "span.id": spanID.String(),
		}, entry.ContextMap())
	})
}
