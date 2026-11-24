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
			newLogger,
			newRelay,
			newHTTPClientOption,
			newTracer,
			newTracerProvider,
			newSpanTracer,
		),
		fx.WithLogger(newFxEventLogger),
	)
}

func newStderr() zapcore.WriteSyncer {
	return zapcore.Lock(os.Stderr)
}
