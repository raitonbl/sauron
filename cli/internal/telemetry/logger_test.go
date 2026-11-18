package telemetry

import (
	"bytes"
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/hecate/cli/internal/config"
)

var build = config.BuildInfo{Name: "hecate", Version: "0.0.1-SNAPSHOT"}

func newTestLogger(t *testing.T, level string) (*bytes.Buffer, func(msg string)) {
	t.Helper()
	var out bytes.Buffer
	logger, err := NewLogger(build, config.Configuration{Log: config.Log{Level: level}}, zapcore.AddSync(&out))
	require.NoError(t, err)
	return &out, func(msg string) { logger.Info(msg) }
}

func TestNewLoggerWritesECS(t *testing.T) {
	out, info := newTestLogger(t, "info")

	info("scenario started")

	var entry map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &entry))
	assert.Equal(t, "scenario started", entry["message"])
	assert.Equal(t, "info", entry["log.level"])
	assert.Equal(t, "hecate", entry["service.name"])
	assert.Equal(t, "0.0.1-SNAPSHOT", entry["service.version"])
	assert.Contains(t, entry, "ecs.version")
	assert.Contains(t, entry, "@timestamp")
}

func TestNewLoggerLevel(t *testing.T) {
	out, info := newTestLogger(t, "warn")
	info("hidden below warn")
	assert.Empty(t, out.String())

	_, err := NewLogger(build, config.Configuration{Log: config.Log{Level: "loud"}}, zapcore.AddSync(&bytes.Buffer{}))
	assert.Error(t, err)
}

func TestNewFxEventLogger(t *testing.T) {
	tests := []struct {
		name  string
		level string
		want  bool
	}{
		{name: "fx events hidden at info", level: "info", want: false},
		{name: "fx events shown at debug", level: "debug", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			logger, err := NewLogger(build, config.Configuration{Log: config.Log{Level: tt.level}}, zapcore.AddSync(&out))
			require.NoError(t, err)

			NewFxEventLogger(logger).LogEvent(&fxevent.Provided{ConstructorName: "NewEngine", OutputTypeNames: []string{"engine.Engine"}})

			assert.Equal(t, tt.want, strings.Contains(out.String(), `"log.logger":"fx"`), out.String())
		})
	}
}
