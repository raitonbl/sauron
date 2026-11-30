// Package telemetry builds the ECS logger, which writes to stderr so stdout stays the commands' output, and to the run's logs.jsonl files.
package telemetry

import (
	"fmt"
	"time"

	"go.elastic.co/ecszap"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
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
	Router *TraceFileRouter    `optional:"true"`
}

// newLogger writes to Stderr, and tees to the logs.jsonl files of Router when the graph has one,
// with mask's secrets, those added later included, masked in both.
func newLogger(in loggerParams) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(in.Cfg.Log.Level)
	if err != nil {
		return nil, fmt.Errorf("telemetry: log level: %w", err)
	}
	core := ecszap.NewCore(ecszap.NewDefaultEncoderConfig(), secretMaskingWriteSyncer{WriteSyncer: in.Stderr, mask: in.Mask}, level)
	if in.Router != nil {
		core = zapcore.NewTee(core, newTraceFileLogCore(in.Router, level, in.Mask))
	}
	return zap.New(core, zap.AddCaller(), zap.WithClock(utcClock{})).With(
		zap.String("service.name", in.Build.Name),
		zap.String("service.version", in.Build.Version),
	), nil
}

// newFxEventLogger logs fx's events at debug, so they show only with log.level=debug; its errors stay at error.
func newFxEventLogger(logger *zap.Logger) fxevent.Logger {
	l := &fxevent.ZapLogger{Logger: logger.Named("fx")}
	l.UseLogLevel(zapcore.DebugLevel)
	return l
}

// utcClock dates log lines in UTC, whatever the machine's zone.
type utcClock struct{}

func (utcClock) Now() time.Time { return time.Now().UTC() }

func (utcClock) NewTicker(d time.Duration) *time.Ticker { return time.NewTicker(d) }
