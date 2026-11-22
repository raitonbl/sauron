package plugin

import (
	"github.com/hashicorp/go-hclog"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// newHCLogger gives go-plugin, and the plugins' stderr it relays, Sauron's logger:
// every line becomes one log entry of logger, at debug when logger shows debug.
func newHCLogger(logger *zap.Logger) hclog.Logger {
	level := hclog.Info
	if logger.Core().Enabled(zapcore.DebugLevel) {
		level = hclog.Debug
	}
	return hclog.New(&hclog.LoggerOptions{
		Name:       "plugin",
		Level:      level,
		Output:     zap.NewStdLog(logger.Named("plugin")).Writer(),
		JSONFormat: true,
	})
}
