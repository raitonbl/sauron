package telemetry

import (
	"bytes"
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/hecate/cli/internal/config"
)

var build = config.BuildInfo{Name: "hecate", Version: "0.0.1-SNAPSHOT"}

// newConfiguration returns the configuration that logs at level.
func newConfiguration(level string) config.Configuration {
	return config.Configuration{Log: config.Log{Level: level}}
}

func TestNewLogger(t *testing.T) {
	tests := []struct {
		name    string
		level   string
		want    map[string]any
		wantErr string
	}{
		{
			name:  "writes ECS, tagged with the service",
			level: "info",
			want:  map[string]any{"message": "scenario started", "log.level": "info", "service.name": "hecate", "service.version": "0.0.1-SNAPSHOT"},
		},
		{name: "hides what is below its level", level: "warn"},
		{name: "rejects an unknown level", level: "loud", wantErr: "telemetry: log level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer

			// Act
			logger, err := NewLogger(build, newConfiguration(tt.level), zapcore.AddSync(&out))

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			logger.Info("scenario started")
			if tt.want == nil {
				assert.Empty(t, out.String())
				return
			}
			var entry map[string]any
			require.NoError(t, json.Unmarshal(out.Bytes(), &entry))
			for k, v := range tt.want {
				assert.Equal(t, v, entry[k], k)
			}
			assert.Contains(t, entry, "ecs.version")
			assert.Contains(t, entry, "@timestamp")
		})
	}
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
			// Arrange
			var out bytes.Buffer
			logger, err := NewLogger(build, newConfiguration(tt.level), zapcore.AddSync(&out))
			require.NoError(t, err)

			// Act
			NewFxEventLogger(logger).LogEvent(&fxevent.Provided{ConstructorName: "NewEngine", OutputTypeNames: []string{"engine.Engine"}})

			// Assert
			assert.Equal(t, tt.want, strings.Contains(out.String(), `"log.logger":"fx"`), out.String())
		})
	}
}

func TestNewFxOptions(t *testing.T) {
	tests := []struct {
		name    string
		level   string
		wantErr string
	}{
		{name: "provides the logger", level: "error"},
		{name: "fails the graph on a bad level", level: "loud", wantErr: "telemetry: log level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var logger *zap.Logger
			app := fx.New(fx.Supply(build, newConfiguration(tt.level)), NewFxOptions(), fx.Populate(&logger))

			// Act
			err := app.Err()

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, logger)
		})
	}
}
