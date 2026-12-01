// Package telemetry builds the logger and the tracing; logs go to stderr, so stdout stays the commands' output.
package telemetry

import (
	"fmt"
	"time"

	"go.elastic.co/ecszap"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type loggerParams struct {
	fx.In
	Build  config.BuildInfo
	Cfg    config.Configuration
	Mask   *config.SecretMask
	Stderr zapcore.WriteSyncer `name:"stderr"`
}

// Secrets added to the mask after the logger is built are masked too.
func newLogger(in loggerParams) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(in.Cfg.Log.Level)
	if err != nil {
		return nil, fmt.Errorf("telemetry: log level: %w", err)
	}
	return in.loggerFrom(in.stderrCore(level)), nil
}

func newLoggerWithTraceFiles(in loggerParams, router *TraceFileRouter) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(in.Cfg.Log.Level)
	if err != nil {
		return nil, fmt.Errorf("telemetry: log level: %w", err)
	}
	return in.loggerFrom(zapcore.NewTee(in.stderrCore(level), newTraceFileLogCore(router, level, in.Mask))), nil
}

func (in loggerParams) stderrCore(level zapcore.Level) zapcore.Core {
	return ecszap.NewCore(ecszap.NewDefaultEncoderConfig(), secretMaskingWriteSyncer{WriteSyncer: in.Stderr, mask: in.Mask}, level)
}

func (in loggerParams) loggerFrom(core zapcore.Core) *zap.Logger {
	return zap.New(core, zap.AddCaller(), zap.WithClock(utcClock{})).With(
		zap.String("service.name", in.Build.Name),
		zap.String("service.version", in.Build.Version),
	)
}

type utcClock struct{}

func (utcClock) Now() time.Time { return time.Now().UTC() }

func (utcClock) NewTicker(d time.Duration) *time.Ticker { return time.NewTicker(d) }
