package telemetry

import (
	"os"

	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"
)

// NewFxOptions provides the ECS zap logger, writing to stderr, and makes it fx's own
// event logger.
func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(newStderr, NewLogger),
		fx.Invoke(startTracing),
		fx.WithLogger(NewFxEventLogger),
	)
}

func newStderr() zapcore.WriteSyncer {
	return zapcore.Lock(os.Stderr)
}
