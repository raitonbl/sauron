package plugin

import (
	"fmt"
	"io"
	"strconv"

	"github.com/hashicorp/go-hclog"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// Every line of go-plugin and of the plugins' stderr is one entry of logger, at its own
// level. go-plugin reads the returned logger's level to skip a plugin's lines early.
func newHCLogger(logger *zap.Logger, mask *config.SecretMask) hclog.Logger {
	level := hclog.Info
	if logger.Core().Enabled(zapcore.DebugLevel) {
		level = hclog.Debug
	}
	hc := hclog.NewInterceptLogger(&hclog.LoggerOptions{Name: "plugin", Level: level, Output: io.Discard})
	hc.RegisterSink(zapSink{logger: logger, mask: mask})
	return hc
}

// zapSink is a struct, not a func, because hclog keeps its sinks as map keys.
type zapSink struct {
	logger *zap.Logger
	mask   *config.SecretMask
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
		fields = append(fields, zap.Any(s.fieldKey(args[i]), s.maskNumbers(args[i+1])))
	}
	entry.Write(fields...)
}

func (s zapSink) fieldKey(key any) string {
	if s, ok := key.(string); ok {
		return s
	}
	return fmt.Sprint(key)
}

// maskNumbers turns a number whose text holds a secret into its masked text, at any
// depth: the log writer masks only strings, and go-plugin reads a plugin's numbers as
// float64, so a sensitive number setting would reach the logs in its own digits.
func (s zapSink) maskNumbers(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = s.maskNumbers(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = s.maskNumbers(item)
		}
		return out
	case string, bool, nil:
		return value
	}
	f, ok := number(value)
	if !ok {
		return value
	}
	text := strconv.FormatFloat(f, 'f', -1, 64)
	if masked := s.mask.Mask(text); masked != text {
		return masked
	}
	return value
}
