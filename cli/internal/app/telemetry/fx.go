package telemetry

import (
	"os"

	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type Option func(*fxOptions)

type fxOptions struct {
	tracing bool
}

func NewFxOption(opts ...Option) fx.Option {
	var o fxOptions
	for _, opt := range opts {
		opt(&o)
	}
	graph := fx.Options(
		fx.Provide(
			fx.Annotate(newLockedStderr, fx.ResultTags(`name:"stderr"`)),
			newRelay,
			newTracerProvider,
			newTracer,
		),
		fx.WithLogger(newFxEventLogger),
	)
	if o.tracing {
		return fx.Options(graph, fx.Provide(newTraceFileRouter, newLoggerWithTraceFiles, newHookedRecordingTracing))
	}
	return fx.Options(graph, fx.Provide(newLogger, newNoopTracing))
}

// Records the spans the default tracer drops: each goes to its trace's file and, when
// OTEL_TRACES_EXPORTER is console, to stderr. The logger also writes to the trace files.
func WithTracing() Option {
	return func(o *fxOptions) { o.tracing = true }
}

func newHookedRecordingTracing(lc fx.Lifecycle, in recordingTracingParams) *tracing {
	t := newRecordingTracing(in)
	lc.Append(fx.Hook{OnStart: t.start, OnStop: t.stop})
	return t
}

// Logs fx's events at debug, so they show only with log.level=debug; its errors stay at error.
func newFxEventLogger(logger *zap.Logger) fxevent.Logger {
	l := &fxevent.ZapLogger{Logger: logger.Named("fx")}
	l.UseLogLevel(zapcore.DebugLevel)
	return l
}

func newLockedStderr() zapcore.WriteSyncer {
	return zapcore.Lock(os.Stderr)
}
