package telemetry

import (
	"os"

	"go.uber.org/fx"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// NewFxOptions provides the ECS zap logger, writing to stderr, and makes it fx's own
// event logger, and provides the *http.Client that reaches the outside systems with
// traces and debug logs.
func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(newStderr, NewLogger, newHTTPClient, newTracing),
		fx.Invoke(func(tracing.Relay) {}), // tracing starts with every command, used or not
		fx.WithLogger(NewFxEventLogger),
	)
}

func newStderr() zapcore.WriteSyncer {
	return zapcore.Lock(os.Stderr)
}
