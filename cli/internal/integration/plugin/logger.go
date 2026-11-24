package plugin

import (
	"github.com/hashicorp/go-hclog"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Every line of go-plugin and of the plugins' stderr is one entry of logger.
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
