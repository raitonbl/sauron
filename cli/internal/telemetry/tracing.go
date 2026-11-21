package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// startTracing installs the tracer provider when the fx application starts, from the
// OTEL_* environment, and flushes it when the application stops, before the CLI exits.
func startTracing(lc fx.Lifecycle, build config.BuildInfo) {
	var shutdown tracing.Shutdown
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			s, err := tracing.Setup(ctx, build.Name, build.Version)
			if err != nil {
				return err //nolint:wrapcheck // tracing's own
			}
			shutdown = s
			return nil
		},
		OnStop: func(ctx context.Context) error {
			if shutdown == nil {
				return nil
			}
			return shutdown(ctx)
		},
	})
}

// WithTrace returns logger with the ECS trace.id and span.id of the span in ctx, so a
// log line links to its trace; logger itself when ctx carries no span.
func WithTrace(ctx context.Context, logger *zap.Logger) *zap.Logger {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return logger
	}
	return logger.With(zap.String("trace.id", sc.TraceID().String()), zap.String("span.id", sc.SpanID().String()))
}
