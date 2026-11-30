package plugin

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestNewHCLogger(t *testing.T) {
	pairs := []any{"image", "nginx", "timestamp", "2026-11-25T10:00:00.000Z", "trace.id", "0af7651916cd43dd8448eb211c80319c"}
	tests := []struct {
		name        string
		level       zapcore.Level
		secrets     []string
		send        func(l hclog.Logger)
		wantLevel   hclog.Level
		wantEntries []zappedLine
	}{
		{
			name:      "a plugin's line is one entry of its own message and pairs",
			level:     zapcore.DebugLevel,
			send:      func(l hclog.Logger) { l.Info("checking the image", pairs...) },
			wantLevel: hclog.Debug,
			wantEntries: []zappedLine{{
				level: zapcore.InfoLevel, logger: "plugin.registry.bin", msg: "checking the image",
				fields: map[string]any{"image": "nginx", "timestamp": "2026-11-25T10:00:00.000Z", "trace.id": "0af7651916cd43dd8448eb211c80319c"},
			}},
		},
		{
			name:    "a sensitive number is masked at any depth, as the mask holds its text",
			level:   zapcore.DebugLevel,
			secrets: []string{"424242"},
			send: func(l hclog.Logger) {
				l.Info("configured", "pin", float64(424242), "port", float64(8080), "pins", []any{float64(1424242), "424242"}, "auth", map[string]any{"pin": float64(424242)})
			},
			wantLevel: hclog.Debug,
			wantEntries: []zappedLine{{
				level: zapcore.InfoLevel, logger: "plugin.registry.bin", msg: "configured",
				fields: map[string]any{"pin": "***", "port": float64(8080), "pins": []any{"1***", "424242"}, "auth": map[string]any{"pin": "***"}},
			}},
		},
		{
			name:  "debug, info, warn and error keep their level",
			level: zapcore.DebugLevel,
			send: func(l hclog.Logger) {
				l.Debug("d")
				l.Info("i")
				l.Warn("w")
				l.Error("e")
			},
			wantLevel: hclog.Debug,
			wantEntries: []zappedLine{
				{level: zapcore.DebugLevel, logger: "plugin.registry.bin", msg: "d", fields: map[string]any{}},
				{level: zapcore.InfoLevel, logger: "plugin.registry.bin", msg: "i", fields: map[string]any{}},
				{level: zapcore.WarnLevel, logger: "plugin.registry.bin", msg: "w", fields: map[string]any{}},
				{level: zapcore.ErrorLevel, logger: "plugin.registry.bin", msg: "e", fields: map[string]any{}},
			},
		},
		{
			name:      "trace writes nothing, even at debug",
			level:     zapcore.DebugLevel,
			send:      func(l hclog.Logger) { l.Trace("t") },
			wantLevel: hclog.Debug,
		},
		{
			name:      "at info a debug line writes nothing",
			level:     zapcore.InfoLevel,
			send:      func(l hclog.Logger) { l.Debug("d") },
			wantLevel: hclog.Info,
		},
		{
			name:      "at warn an info line writes nothing",
			level:     zapcore.WarnLevel,
			send:      func(l hclog.Logger) { l.Info("i") },
			wantLevel: hclog.Info,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			core, logs := observer.New(tt.level)
			mask := &config.SecretMask{}
			mask.Add(tt.secrets...)
			logger := newHCLogger(zap.New(core), mask)

			// Act
			tt.send(logger.Named("registry").Named("bin"))

			// Assert
			assert.Equal(t, tt.wantLevel, logger.GetLevel())
			var got []zappedLine
			for _, entry := range logs.All() {
				got = append(got, zappedLine{level: entry.Level, logger: entry.LoggerName, msg: entry.Message, fields: entry.ContextMap()})
				for _, f := range entry.Context {
					if f.Key == "trace.id" {
						assert.Equal(t, zapcore.StringType, f.Type, "trace.id is the string field the trace file core routes by")
					}
				}
			}
			assert.Equal(t, tt.wantEntries, got)
		})
	}
}

type zappedLine struct {
	level  zapcore.Level
	logger string
	msg    string
	fields map[string]any
}

func TestPluginStderrReachesAnInterceptSink(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name     string
		wantLine sunkLine
		wantArgs map[string]any
	}{
		{
			name:     "an hclog JSON line the plugin writes before it serves",
			wantLine: sunkLine{name: "plugin.registry." + filepath.Base(self), level: hclog.Warn, msg: "spike"},
			wantArgs: map[string]any{"trace.id": "0af7651916cd43dd8448eb211c80319c", "image": "nginx"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			logger := hclog.NewInterceptLogger(&hclog.LoggerOptions{Name: "plugin", Level: hclog.Debug, Output: io.Discard})
			accepted := make(chan struct{})
			sink := &MockBasedSinkAdapter{}
			sink.On("Accept", mock.Anything, mock.Anything, tt.wantLine.msg, mock.Anything).Run(func(mock.Arguments) { close(accepted) }).Once()
			sink.On("Accept", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			logger.RegisterSink(sink)

			// Act
			ext, err := newLauncher(logger, nil, noop.NewTracerProvider())("registry", self)
			require.NoError(t, err)
			t.Cleanup(func() { _ = ext.Close() })

			// Assert
			select {
			case <-accepted:
			case <-time.After(5 * time.Second):
				require.FailNow(t, "the line never reached the sink", tt.wantLine.msg)
			}
			sink.AssertCalled(t, "Accept", tt.wantLine.name, tt.wantLine.level, tt.wantLine.msg, mock.MatchedBy(holdsPairs(tt.wantArgs)))
		})
	}
}

type sunkLine struct {
	name  string
	level hclog.Level
	msg   string
}

// Whether hclog's key-value args hold every pair of want.
func holdsPairs(want map[string]any) func(args []any) bool {
	return func(args []any) bool {
		pairs := map[string]any{}
		for i := 0; i+1 < len(args); i += 2 {
			key, _ := args[i].(string)
			pairs[key] = args[i+1]
		}
		for key, value := range want {
			if pairs[key] != value {
				return false
			}
		}
		return true
	}
}
