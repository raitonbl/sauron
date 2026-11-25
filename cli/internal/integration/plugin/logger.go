package plugin

import (
	"fmt"
	"io"

	"github.com/hashicorp/go-hclog"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Every line of go-plugin and of the plugins' stderr is one entry of logger, at its own
// level. go-plugin reads the returned logger's level to skip a plugin's lines early.
func newHCLogger(logger *zap.Logger) hclog.Logger {
	level := hclog.Info
	if logger.Core().Enabled(zapcore.DebugLevel) {
		level = hclog.Debug
	}
	hc := hclog.NewInterceptLogger(&hclog.LoggerOptions{Name: "plugin", Level: level, Output: io.Discard})
	hc.RegisterSink(zapSink{logger: logger})
	return hc
}

// zapSink is a struct, not a func, because hclog keeps its sinks as map keys.
type zapSink struct {
	logger *zap.Logger
}

var zapLevels = map[hclog.Level]zapcore.Level{
	hclog.Debug: zapcore.DebugLevel,
	hclog.Info:  zapcore.InfoLevel,
	hclog.Warn:  zapcore.WarnLevel,
	hclog.Error: zapcore.ErrorLevel,
}

// Accept is called whatever the intercept logger's level, so it drops Trace, which zap
// has no level for, and what logger does not enable. A trace.id among args stays a
// string field, which routes the entry to its scenario's logs.
func (s zapSink) Accept(name string, level hclog.Level, msg string, args ...any) {
	zl, ok := zapLevels[level]
	if !ok {
		return
	}
	entry := s.logger.Named(name).Check(zl, msg)
	if entry == nil {
		return
	}
	fields := make([]zap.Field, 0, len(args)/2)
	for i := 0; i+1 < len(args); i += 2 {
		fields = append(fields, zap.Any(fieldKey(args[i]), args[i+1]))
	}
	entry.Write(fields...)
}

func fieldKey(key any) string {
	if s, ok := key.(string); ok {
		return s
	}
	return fmt.Sprint(key)
}
