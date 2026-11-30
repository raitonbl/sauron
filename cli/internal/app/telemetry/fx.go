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
			fx.Annotate(newStderr, fx.ResultTags(`name:"stderr"`)),
			newRelay,
			newTracerProvider,
			newSpanTracer,
		),
		fx.WithLogger(newFxEventLogger),
	)
	if o.tracing {
		return fx.Options(graph, fx.Provide(newTraceFileRouter, newTracingLogger, newHookedRecordingTracer))
	}
	return fx.Options(graph, fx.Provide(newLogger, newTracer))
}

// WithTracing records the spans that the tracer of NewFxOption drops: each goes to its trace's
// file through the TraceFileRouter it provides, and to the console when OTEL_TRACES_EXPORTER is
// console. The logger also writes to the trace files.
func WithTracing() Option {
	return func(o *fxOptions) { o.tracing = true }
}

func newHookedRecordingTracer(lc fx.Lifecycle, in recordingTracerParams) *tracer {
	t := newRecordingTracer(in)
	lc.Append(fx.Hook{OnStart: t.start, OnStop: t.stop})
	return t
}

// newFxEventLogger logs fx's events at debug, so they show only with log.level=debug; its errors stay at error.
func newFxEventLogger(logger *zap.Logger) fxevent.Logger {
	l := &fxevent.ZapLogger{Logger: logger.Named("fx")}
	l.UseLogLevel(zapcore.DebugLevel)
	return l
}

func newStderr() zapcore.WriteSyncer {
	return zapcore.Lock(os.Stderr)
}
