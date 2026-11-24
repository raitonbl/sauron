package telemetry

import (
	"bytes"
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewLogger(t *testing.T) {
	tests := []struct {
		name    string
		level   string
		want    map[string]any
		wantMsg string
	}{
		{
			name:  "writes ECS, tagged with the service",
			level: "info",
			want:  map[string]any{"message": "scenario started", "log.level": "info", "service.name": "sauron", "service.version": "0.0.1-SNAPSHOT"},
		},
		{name: "hides what is below its level", level: "warn"},
		{name: "rejects an unknown level", level: "loud", wantMsg: "telemetry: log level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer

			// Act
			logger, err := newLogger(build, newConfiguration(tt.level), zapcore.AddSync(&out), nil)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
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
			logger, err := newLogger(build, newConfiguration(tt.level), zapcore.AddSync(&out), nil)
			require.NoError(t, err)

			// Act
			newFxEventLogger(logger).LogEvent(&fxevent.Provided{ConstructorName: "NewEngine", OutputTypeNames: []string{"engine.Engine"}})

			// Assert
			assert.Equal(t, tt.want, strings.Contains(out.String(), `"log.logger":"fx"`), out.String())
		})
	}
}

func TestNewLoggerTeesToFiles(t *testing.T) {
	tests := []struct {
		name  string
		level string
		log   func(logger *zap.Logger)
		// wantStderr, wantFile and wantScenario are the messages of stderr, of the run's
		// logs.jsonl and of the scenario's.
		wantStderr   []string
		wantFile     []string
		wantScenario []string
		// maskedInFile rows log the configuration's token; only the file's text is pinned.
		maskedInFile bool
	}{
		{
			name:  "a line goes to stderr and to the run's file",
			level: "info",
			log: func(logger *zap.Logger) {
				logger.Info("scenario started")
			},
			wantStderr: []string{"scenario started"},
			wantFile:   []string{"scenario started"},
		},
		{
			name:  "a line with trace.id goes to stderr and to its scenario's file",
			level: "info",
			log: func(logger *zap.Logger) {
				logger.With(zap.String("trace.id", scenarioTraceID)).Info("step ran")
			},
			wantStderr:   []string{"step ran"},
			wantScenario: []string{"step ran"},
		},
		{
			name:  "the file hides what is below log.level, as stderr does",
			level: "warn",
			log: func(logger *zap.Logger) {
				logger.Debug("fx event")
				logger.Info("scenario started")
				logger.Warn("slow engine")
			},
			wantStderr: []string{"slow engine"},
			wantFile:   []string{"slow engine"},
		},
		{
			name:  "the file shows debug lines at log.level debug, as stderr does",
			level: "debug",
			log: func(logger *zap.Logger) {
				logger.Debug("fx event")
			},
			wantStderr: []string{"fx event"},
			wantFile:   []string{"fx event"},
		},
		{
			name:  "a known secret is masked in the file",
			level: "info",
			log: func(logger *zap.Logger) {
				logger.Info("push with " + knownSecret)
			},
			wantFile:     []string{"push with ***"},
			maskedInFile: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			router := newTraceFileRouter()
			t.Cleanup(func() { assert.NoError(t, router.close()) })
			require.NoError(t, router.Open("", root))
			require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
			var stderr bytes.Buffer
			cfg := newConfiguration(tt.level)
			cfg.Repository = config.Repository{Token: knownSecret}
			logger, err := newLogger(build, cfg, zapcore.AddSync(&stderr), router)
			require.NoError(t, err)

			// Act
			tt.log(logger)

			// Assert
			var onStderr []string
			for line := range bytes.Lines(stderr.Bytes()) {
				var e map[string]any
				require.NoError(t, json.Unmarshal(line, &e))
				onStderr = append(onStderr, e["message"].(string))
				assert.Equal(t, "sauron", e["service.name"])
			}
			if tt.maskedInFile {
				assert.Len(t, onStderr, 1)
			} else {
				assert.Equal(t, tt.wantStderr, onStderr)
			}
			assert.Equal(t, tt.wantFile, logMessagesIn(t, root))
			assert.Equal(t, tt.wantScenario, logMessagesIn(t, filepath.Join(root, "s1")))
			for _, e := range logEntriesIn(t, filepath.Join(root, logsFile)) {
				assert.Equal(t, "sauron", e["service.name"])
				assert.Contains(t, e, "ecs.version")
				assert.Contains(t, e, "@timestamp")
			}
		})
	}
}
