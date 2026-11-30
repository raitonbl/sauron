// Package telemetry builds the ECS logger, which writes to stderr so stdout stays the commands' output, and to the run's logs.jsonl files.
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

// newLogger writes to Stderr, with mask's secrets, those added later included, masked.
func newLogger(in loggerParams) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(in.Cfg.Log.Level)
	if err != nil {
		return nil, fmt.Errorf("telemetry: log level: %w", err)
	}
	return in.build(in.stderrCore(level)), nil
}

// newTracingLogger is newLogger teeing to the logs.jsonl files of router, masked the same way.
func newTracingLogger(in loggerParams, router *TraceFileRouter) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(in.Cfg.Log.Level)
	if err != nil {
		return nil, fmt.Errorf("telemetry: log level: %w", err)
	}
	return in.build(zapcore.NewTee(in.stderrCore(level), newTraceFileLogCore(router, level, in.Mask))), nil
}

func (in loggerParams) stderrCore(level zapcore.Level) zapcore.Core {
	return ecszap.NewCore(ecszap.NewDefaultEncoderConfig(), secretMaskingWriteSyncer{WriteSyncer: in.Stderr, mask: in.Mask}, level)
}

func (in loggerParams) build(core zapcore.Core) *zap.Logger {
	return zap.New(core, zap.AddCaller(), zap.WithClock(utcClock{})).With(
		zap.String("service.name", in.Build.Name),
		zap.String("service.version", in.Build.Version),
	)
}

// utcClock dates log lines in UTC, whatever the machine's zone.
type utcClock struct{}

func (utcClock) Now() time.Time { return time.Now().UTC() }

func (utcClock) NewTicker(d time.Duration) *time.Ticker { return time.NewTicker(d) }
