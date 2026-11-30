package telemetry

import (
	"os"

	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"
)

func NewFxOption() fx.Option {
	return fx.Options(
		fx.Provide(
			fx.Annotate(newStderr, fx.ResultTags(`name:"stderr"`)),
			newLogger,
			newRelay,
			newTracer,
			newTracerProvider,
			newSpanTracer,
		),
		fx.WithLogger(newFxEventLogger),
	)
}

// WithTracing records the spans that the tracer of NewFxOption drops: each goes to its trace's
// file through the TraceFileRouter it provides, and to the console when OTEL_TRACES_EXPORTER is console.
func WithTracing() fx.Option {
	return fx.Options(
		fx.Provide(newTraceFileRouter),
		fx.Decorate(newRecordingTracer),
	)
}

func newStderr() zapcore.WriteSyncer {
	return zapcore.Lock(os.Stderr)
}
