package telemetry

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/plugin-sdk/extension"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const (
	otherTraceID = "0af7651916cd43dd8448eb211c80319c"
	knownSecret  = "ghp_0123456789abcdef"
	// A secret holding what JSON escapes.
	quotedSecret = `p@ss\"w0rd-2026`
)

// Nil when the file is absent.
func logEntriesIn(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	var entries []map[string]any
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		var entry map[string]any
		require.NoError(t, json.Unmarshal(lines.Bytes(), &entry), "a line is one JSON object: %s", lines.Bytes())
		entries = append(entries, entry)
	}
	require.NoError(t, lines.Err())
	return entries
}

func logMessagesIn(t *testing.T, dir string) []string {
	t.Helper()
	var messages []string
	for _, e := range logEntriesIn(t, filepath.Join(dir, logsFileName)) {
		messages = append(messages, e["message"].(string))
	}
	return messages
}

func TestTraceFileLogCore(t *testing.T) {
	secretMask := config.NewSecretMask(config.Configuration{
		Repository: config.Repository{Token: knownSecret},
		HTTP:       config.HTTP{Proxy: config.Proxy{Password: quotedSecret}},
	})
	tests := []struct {
		name  string
		level zapcore.Level
		act   func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string)
		// The messages of each folder's logs.jsonl, by folder under root.
		want map[string][]string
	}{
		{
			name: "a line with trace.id goes to its scenario's file",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				logger.With(zap.String("trace.id", scenarioTraceID)).Info("step ran")
			},
			want: map[string][]string{"s1": {"step ran"}, ".": nil},
		},
		{
			name: "a bare line goes to the run's file",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				logger.Info("plugin started")
			},
			want: map[string][]string{".": {"plugin started"}, "s1": nil},
		},
		{
			name: "a line of a trace that is not open goes to the run's file",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				logger.With(zap.String("trace.id", otherTraceID)).Info("unknown trace")
			},
			want: map[string][]string{".": {"unknown trace"}},
		},
		{
			name: "a line of a closed trace goes to the run's file",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				scenario := logger.With(zap.String("trace.id", scenarioTraceID))
				scenario.Info("inside")
				require.NoError(t, router.Close(scenarioTraceID))
				scenario.Info("after")
			},
			want: map[string][]string{"s1": {"inside"}, ".": {"after"}},
		},
		{
			name: "two traces open at once write their own files",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				require.NoError(t, router.Open(scenarioTraceID, filepath.Join(root, "s1")))
				require.NoError(t, router.Open(otherTraceID, filepath.Join(root, "s2")))
				a := logger.With(zap.String("trace.id", scenarioTraceID))
				b := logger.With(zap.String("trace.id", otherTraceID))
				b.Info("b one")
				a.Info("a one")
				b.Info("b two")
			},
			want: map[string][]string{"s1": {"a one"}, "s2": {"b one", "b two"}, ".": nil},
		},
		{
			name: "nothing is written before the run's file opens",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				logger.Info("before")
				logger.With(zap.String("trace.id", scenarioTraceID)).Info("before, of a trace")
				require.NoError(t, router.Open("", root))
				logger.Info("after")
			},
			want: map[string][]string{".": {"after"}},
		},
		{
			name:  "a line below the level is not written",
			level: zapcore.WarnLevel,
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				logger.Info("hidden")
				logger.Warn("shown")
			},
			want: map[string][]string{".": {"shown"}},
		},
		{
			name: "a known secret is masked in the message and in the fields",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				logger.Info("push with "+knownSecret, zap.String("detail", "token="+knownSecret))
			},
			want: map[string][]string{".": {"push with ***"}},
		},
		{
			name: "a secret that JSON escapes is masked in the message and in the fields",
			act: func(t *testing.T, logger *zap.Logger, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				logger.With(zap.String("proxy", quotedSecret)).Error("proxy "+quotedSecret+"\n refused",
					zap.String("detail", "password="+quotedSecret), zap.Error(errors.New("dial: "+quotedSecret)))
			},
			want: map[string][]string{".": {"proxy ***\n refused"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			router := newTraceFileRouter()
			t.Cleanup(func() { assert.NoError(t, router.closeAll()) })
			logger := zap.New(newTraceFileLogCore(router, tt.level, secretMask))

			// Act
			tt.act(t, logger, router, root)

			// Assert
			for dir, messages := range tt.want {
				assert.Equal(t, messages, logMessagesIn(t, filepath.Join(root, dir)), dir)
			}
			for _, e := range logEntriesIn(t, filepath.Join(root, logsFileName)) {
				assert.NotContains(t, fmt.Sprint(e), knownSecret)
				assert.NotContains(t, fmt.Sprint(e), quotedSecret)
			}
		})
	}
}

func TestTraceFileLogCoreReportsProgress(t *testing.T) {
	type progress struct {
		message string
		attempt int
	}
	const sentence = "Waiting for gitlab: no workflow found yet"
	tests := []struct {
		name string
		act  func(logger *zap.Logger, router *TraceFileRouter)
		want []progress
		// The messages of the scenario's logs.jsonl.
		wantLogged []string
	}{
		{
			name: "a core line below the file's level is reported, not written",
			act: func(logger *zap.Logger, _ *TraceFileRouter) {
				logger.With(zap.String("trace.id", scenarioTraceID)).Debug(sentence,
					zap.String(extension.ProgressKey, sentence), zap.Int(extension.AttemptKey, 7))
			},
			want: []progress{{sentence, 7}},
		},
		{
			name: "a plugin's line, its attempt a float64 and its trace.id a field, is reported",
			act: func(logger *zap.Logger, _ *TraceFileRouter) {
				logger.Info(sentence, zap.String("trace.id", scenarioTraceID),
					zap.String(extension.ProgressKey, sentence), zap.Any(extension.AttemptKey, float64(2)))
			},
			want:       []progress{{sentence, 2}},
			wantLogged: []string{sentence},
		},
		{
			name: "a line without an attempt is no progress",
			act: func(logger *zap.Logger, _ *TraceFileRouter) {
				logger.With(zap.String("trace.id", scenarioTraceID)).Info(sentence, zap.String(extension.ProgressKey, sentence))
			},
			wantLogged: []string{sentence},
		},
		{
			name: "another trace's progress is not reported",
			act: func(logger *zap.Logger, _ *TraceFileRouter) {
				logger.With(zap.String("trace.id", otherTraceID)).Debug(sentence,
					zap.String(extension.ProgressKey, sentence), zap.Int(extension.AttemptKey, 1))
			},
		},
		{
			name: "a closed trace's progress is not reported",
			act: func(logger *zap.Logger, router *TraceFileRouter) {
				_ = router.Close(scenarioTraceID)
				logger.With(zap.String("trace.id", scenarioTraceID)).Debug(sentence,
					zap.String(extension.ProgressKey, sentence), zap.Int(extension.AttemptKey, 1))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			router := newTraceFileRouter()
			t.Cleanup(func() { assert.NoError(t, router.closeAll()) })
			require.NoError(t, router.Open(scenarioTraceID, root))
			var got []progress
			router.OnProgress(scenarioTraceID, func(message string, attempt int) { got = append(got, progress{message, attempt}) })
			logger := zap.New(newTraceFileLogCore(router, zapcore.InfoLevel, config.NewSecretMask(config.Configuration{})))

			// Act
			tt.act(logger, router)

			// Assert
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantLogged, logMessagesIn(t, root))
		})
	}
}
