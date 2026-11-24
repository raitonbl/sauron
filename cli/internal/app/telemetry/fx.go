package telemetry

import (
	"os"

	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"
)

func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			newStderr,
			fx.Annotate(newLogger, fx.ParamTags(``, ``, ``, `optional:"true"`)),
			newRelay,
			newHTTPClientOption,
			newTracer,
			newTracerProvider,
			newSpanTracer,
		),
		fx.WithLogger(newFxEventLogger),
	)
}

// WithTracing records the spans that the tracer of NewFxOptions drops: each goes to its trace's
// file through the TraceFileRouter it provides, and to OTEL_TRACES_EXPORTER's exporter when set.
func WithTracing() fx.Option {
	return fx.Options(
		fx.Provide(newTraceFileRouter),
		fx.Decorate(newRecordingTracer),
	)
}

func newStderr() zapcore.WriteSyncer {
	return zapcore.Lock(os.Stderr)
}
