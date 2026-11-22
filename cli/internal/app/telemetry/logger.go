// Package telemetry builds the logger: zap with the Elastic Common Schema encoder,
// writing to stderr so that stdout stays the commands' output.
package telemetry

import (
	"fmt"

	"go.elastic.co/ecszap"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/hecate/cli/internal/app/config"
)

// NewLogger returns the ECS zap logger at the configured level, tagged with the
// service's name and version, writing to out.
func NewLogger(build config.BuildInfo, cfg config.Configuration, out zapcore.WriteSyncer) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(cfg.Log.Level)
	if err != nil {
		return nil, fmt.Errorf("telemetry: log level: %w", err)
	}
	core := ecszap.NewCore(ecszap.NewDefaultEncoderConfig(), out, level)
	return zap.New(core, zap.AddCaller()).With(
		zap.String("service.name", build.Name),
		zap.String("service.version", build.Version),
	), nil
}

// NewFxEventLogger routes fx's own events to the logger, named "fx". They are logged at
// debug level, so they show only with log.level=debug; fx's errors stay at error level.
func NewFxEventLogger(logger *zap.Logger) fxevent.Logger {
	l := &fxevent.ZapLogger{Logger: logger.Named("fx")}
	l.UseLogLevel(zapcore.DebugLevel)
	return l
}
