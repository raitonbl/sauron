package telemetry

import (
	"bytes"
	"encoding/json/v2"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx/fxevent"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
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
			logger, err := newLogger(loggerParams{Build: build, Cfg: newConfiguration(tt.level), Mask: new(config.SecretMask), Stderr: zapcore.AddSync(&out)})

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
			logger, err := newLogger(loggerParams{Build: build, Cfg: newConfiguration(tt.level), Mask: new(config.SecretMask), Stderr: zapcore.AddSync(&out)})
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
			logger, err := newLogger(loggerParams{Build: build, Cfg: newConfiguration(tt.level), Mask: new(config.SecretMask), Stderr: zapcore.AddSync(&stderr), Router: router})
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
			assert.Equal(t, tt.wantStderr, onStderr)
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

// TestNewLoggerMasksStderr adds each secret to the mask once the logger is built, as the plugin
// registry does.
func TestNewLoggerMasksStderr(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		log    func(logger *zap.Logger)
		// wantMessage and wantDetail are the message and the detail field of the one line on
		// stderr, the same line as in the scenario's logs.jsonl.
		wantMessage string
		wantDetail  string
	}{
		{
			name:   "a known secret is masked in the message and in the fields",
			secret: knownSecret,
			log: func(logger *zap.Logger) {
				logger.Info("push with "+knownSecret, zap.String("detail", "token="+knownSecret))
			},
			wantMessage: "push with ***",
			wantDetail:  "token=***",
		},
		{
			name:   "a secret that JSON escapes is masked in the message and in the fields",
			secret: quotedSecret,
			log: func(logger *zap.Logger) {
				logger.Error("proxy "+quotedSecret+"\n refused", zap.String("detail", "password="+quotedSecret))
			},
			wantMessage: "proxy ***\n refused",
			wantDetail:  "password=***",
		},
		{
			name: "with no secrets configured the line is unchanged",
			log: func(logger *zap.Logger) {
				logger.Info("push with "+knownSecret, zap.String("detail", "token="+knownSecret))
			},
			wantMessage: "push with " + knownSecret,
			wantDetail:  "token=" + knownSecret,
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
			mask := new(config.SecretMask)
			logger, err := newLogger(loggerParams{Build: build, Cfg: newConfiguration("info"), Mask: mask, Stderr: zapcore.AddSync(&stderr), Router: router})
			require.NoError(t, err)
			mask.Add(tt.secret)

			// Act
			tt.log(logger.With(zap.String("trace.id", scenarioTraceID)))

			// Assert
			var onStderr []map[string]any
			for line := range bytes.Lines(stderr.Bytes()) {
				var e map[string]any
				require.NoError(t, json.Unmarshal(line, &e))
				onStderr = append(onStderr, e)
			}
			require.Len(t, onStderr, 1, stderr.String())
			assert.Equal(t, tt.wantMessage, onStderr[0]["message"])
			assert.Equal(t, tt.wantDetail, onStderr[0]["detail"])
			assert.Equal(t, logEntriesIn(t, filepath.Join(root, "s1", logsFile)), onStderr)
		})
	}
}

func TestNewLoggerClock(t *testing.T) {
	tests := []struct {
		name  string
		local *time.Location
	}{
		{name: "timestamps are UTC", local: time.FixedZone("CEST", 2*60*60)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			local := time.Local
			time.Local = tt.local
			t.Cleanup(func() { time.Local = local })
			root := t.TempDir()
			router := newTraceFileRouter()
			t.Cleanup(func() { assert.NoError(t, router.close()) })
			require.NoError(t, router.Open("", root))
			var stderr bytes.Buffer
			logger, err := newLogger(loggerParams{Build: build, Cfg: newConfiguration("info"), Mask: new(config.SecretMask), Stderr: zapcore.AddSync(&stderr), Router: router})
			require.NoError(t, err)

			// Act
			logger.Info("scenario started")

			// Assert
			var onStderr map[string]any
			require.NoError(t, json.Unmarshal(stderr.Bytes(), &onStderr))
			inFile := logEntriesIn(t, filepath.Join(root, logsFile))
			require.Len(t, inFile, 1)
			assert.Regexp(t, `Z$`, onStderr["@timestamp"])
			assert.Regexp(t, `Z$`, inFile[0]["@timestamp"])
		})
	}
}
