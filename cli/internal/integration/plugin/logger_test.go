package plugin

import (
	"testing"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestNewHCLogger(t *testing.T) {
	tests := []struct {
		name      string
		level     zapcore.Level
		wantLevel hclog.Level
		wantLines int
	}{
		{name: "debug shows go-plugin's debug lines", level: zapcore.DebugLevel, wantLevel: hclog.Debug, wantLines: 2},
		{name: "info hides them", level: zapcore.InfoLevel, wantLevel: hclog.Info, wantLines: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			core, logs := observer.New(tt.level)

			// Act
			logger := newHCLogger(zap.New(core))
			logger.Debug("starting plugin")
			logger.Info("plugin started")

			// Assert
			assert.Equal(t, tt.wantLevel, logger.GetLevel())
			assert.Equal(t, tt.wantLines, logs.Len())
			for _, entry := range logs.All() {
				assert.Equal(t, "plugin", entry.LoggerName)
			}
		})
	}
}
