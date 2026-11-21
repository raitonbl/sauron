package telemetry

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/trace"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// errNotStarted is the Relay's answer before the application started tracing.
var errNotStarted = errors.New("telemetry: tracing has not started")

// newTracing installs the tracer provider when the fx application starts and flushes it
// when it stops. The Relay it returns is nil with traces off; otherwise it forwards to
// the one Setup returns at start, so the plugins can be given it before.
func newTracing(lc fx.Lifecycle, build config.BuildInfo) tracing.Relay {
	var shutdown tracing.Shutdown
	var relay tracing.Relay
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			s, r, err := tracing.Setup(ctx, build.Name, build.Version)
			if err != nil {
				return err //nolint:wrapcheck // tracing's own
			}
			shutdown, relay = s, r
			return nil
		},
		OnStop: func(ctx context.Context) error {
			if shutdown == nil {
				return nil
			}
			return shutdown(ctx)
		},
	})
	if !tracing.Enabled() {
		return nil
	}
	return func(ctx context.Context, spans []*tracepb.ResourceSpans) error {
		if relay == nil {
			return errNotStarted
		}
		return relay(ctx, spans)
	}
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
