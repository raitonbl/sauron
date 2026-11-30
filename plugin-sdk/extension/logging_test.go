package extension

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
)

// hclogTimeFormat is hclog's TimeFormatJSON, the layout go-plugin parses @timestamp with.
const hclogTimeFormat = "2006-01-02T15:04:05.000000Z07:00"

const (
	spanTraceID  = "0af7651916cd43dd8448eb211c80319c"
	spanSpanID   = "b7ad6b7169203331"
	otherTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	otherSpanID  = "00f067aa0ba902b7"
)

var authorTime = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

func TestNewHCLogHandler(t *testing.T) {
	tests := []struct {
		name      string
		log       func(ctx context.Context, l *slog.Logger)
		wantLines []map[string]any
	}{
		{
			name: "an info record with two attributes",
			log:  func(_ context.Context, l *slog.Logger) { l.Info("checking the image", "image", "nginx", "attempt", 2) },
			wantLines: []map[string]any{
				{"@level": "info", "@message": "checking the image", "image": "nginx", "attempt": float64(2)},
			},
		},
		{
			name: "the four levels by name, and a level between two by the lower",
			log: func(ctx context.Context, l *slog.Logger) {
				l.Debug("d")
				l.Info("i")
				l.Warn("w")
				l.Error("e")
				l.Log(ctx, slog.LevelInfo+2, "between")
			},
			wantLines: []map[string]any{
				{"@level": "debug", "@message": "d"},
				{"@level": "info", "@message": "i"},
				{"@level": "warn", "@message": "w"},
				{"@level": "error", "@message": "e"},
				{"@level": "info", "@message": "between"},
			},
		},
		{
			name: "a group is a nested object and With attributes are there",
			log: func(_ context.Context, l *slog.Logger) {
				l.With("plugin", "acme").Info("pushed", slog.Group("image", "name", "nginx", "tag", "1.27"))
			},
			wantLines: []map[string]any{
				{
					"@level": "info", "@message": "pushed", "plugin": "acme",
					"image": map[string]any{"name": "nginx", "tag": "1.27"},
				},
			},
		},
		{
			name: "an author's attributes keyed as the line's own are dropped",
			log: func(_ context.Context, l *slog.Logger) {
				l.Warn("kept", "@message", 1, "@level", true, "@timestamp", 3)
			},
			wantLines: []map[string]any{
				{"@level": "warn", "@message": "kept"},
			},
		},
		{
			name: "an author's group keyed as one of the line's own is dropped, however it is opened",
			log: func(_ context.Context, l *slog.Logger) {
				l.Info("kept", slog.Group("@level", "x", 1))
				l.With(slog.Group("@timestamp", "x", 1)).Info("kept")
				l.WithGroup("@message").Info("kept", "x", 1)
				l.WithGroup("@message").With("x", 1).Info("kept")
			},
			wantLines: []map[string]any{
				{"@level": "info", "@message": "kept"},
				{"@level": "info", "@message": "kept"},
				{"@level": "info", "@message": "kept"},
				{"@level": "info", "@message": "kept"},
			},
		},
		{
			name: "an author's msg, level and time keep their keys and leave the line's own alone",
			log: func(_ context.Context, l *slog.Logger) {
				l.Info("checking", "msg", "author text", "level", slog.LevelError, "time", authorTime)
				l.With("msg", "with").Info("checking", slog.Group("", "level", slog.LevelDebug))
				l.WithGroup("g").With("msg", "nested").Info("checking", "time", authorTime)
			},
			wantLines: []map[string]any{
				{"@level": "info", "@message": "checking", "msg": "author text", "level": "ERROR", "time": "2020-01-02T03:04:05Z"},
				{"@level": "info", "@message": "checking", "msg": "with", "level": "DEBUG"},
				{"@level": "info", "@message": "checking", "g": map[string]any{"msg": "nested", "time": "2020-01-02T03:04:05Z"}},
			},
		},
		{
			name: "an author's time JSON cannot hold is written as text",
			log: func(_ context.Context, l *slog.Logger) {
				l.Info("checking", "time", time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))
			},
			wantLines: []map[string]any{
				{"@level": "info", "@message": "checking", "time": "10000-01-01 00:00:00 +0000 UTC"},
			},
		},
		{
			name: "slog's own keys holding an author's numbers keep their keys",
			log: func(_ context.Context, l *slog.Logger) {
				l.Info("kept", "msg", 1, "level", 2, "time", 3)
			},
			wantLines: []map[string]any{
				{"@level": "info", "@message": "kept", "msg": float64(1), "level": float64(2), "time": float64(3)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			logger := slog.New(newHCLogHandler(&buf))

			// Act
			tt.log(t.Context(), logger)

			// Assert
			assert.Equal(t, tt.wantLines, hclogLines(t, buf.String()))
		})
	}
}

func TestLogger(t *testing.T) {
	tests := []struct {
		name     string
		ctx      func(ctx context.Context) context.Context
		logCtx   func(ctx context.Context) context.Context
		wantLine map[string]any
	}{
		{
			name:     "a ctx holding a span",
			ctx:      withSpan(spanTraceID, spanSpanID),
			logCtx:   func(ctx context.Context) context.Context { return ctx },
			wantLine: map[string]any{"@level": "info", "@message": "checking", "trace.id": spanTraceID, "span.id": spanSpanID},
		},
		{
			name:     "a ctx without a span",
			ctx:      func(ctx context.Context) context.Context { return ctx },
			logCtx:   func(ctx context.Context) context.Context { return ctx },
			wantLine: map[string]any{"@level": "info", "@message": "checking"},
		},
		{
			name:     "a line logged with another span's ctx keeps the first ctx's ids",
			ctx:      withSpan(spanTraceID, spanSpanID),
			logCtx:   withSpan(otherTraceID, otherSpanID),
			wantLine: map[string]any{"@level": "info", "@message": "checking", "trace.id": spanTraceID, "span.id": spanSpanID},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var buf bytes.Buffer
			ctx := tt.ctx(t.Context())

			// Act
			logger := newLogger(ctx, newHCLogHandler(&buf))
			logger.InfoContext(tt.logCtx(t.Context()), "checking")

			// Assert
			assert.Equal(t, []map[string]any{tt.wantLine}, hclogLines(t, buf.String()))
			assert.True(t, Logger(ctx).Enabled(ctx, slog.LevelDebug))
		})
	}
}

func withSpan(traceID, spanID string) func(ctx context.Context) context.Context {
	return func(ctx context.Context) context.Context {
		tid, _ := trace.TraceIDFromHex(traceID)
		sid, _ := trace.SpanIDFromHex(spanID)
		return trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: tid, SpanID: sid, TraceFlags: trace.FlagsSampled,
		}))
	}
}

// hclogLines decodes out, one JSON object per line, each ending in a newline; it checks
// each @timestamp parses with hclog's layout and leaves it out of what it returns.
func hclogLines(t *testing.T, out string) []map[string]any {
	t.Helper()
	require.True(t, strings.HasSuffix(out, "\n"), "the last line ends in a newline: %q", out)
	var lines []map[string]any
	for raw := range strings.SplitSeq(strings.TrimSuffix(out, "\n"), "\n") {
		var line map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &line), raw)
		ts, ok := line["@timestamp"].(string)
		require.True(t, ok, "@timestamp is a string: %s", raw)
		_, err := time.Parse(hclogTimeFormat, ts)
		require.NoError(t, err, raw)
		delete(line, "@timestamp")
		lines = append(lines, line)
	}
	return lines
}

func TestWatchProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		var buf bytes.Buffer
		ctx, cancel := context.WithTimeout(withSpan(spanTraceID, spanSpanID)(t.Context()), time.Minute)
		defer cancel()
		logger := func(ctx context.Context) *slog.Logger { return newLogger(ctx, newHCLogHandler(&buf)) }
		probes := 0
		probe := func(context.Context) (int, error) {
			if probes++; probes < 3 {
				return probes, watch.NotYet("the pipeline has not started")
			}
			return probes, nil
		}
		sentence := "Waiting for gitlab: the pipeline has not started"

		// Act
		_, err := watch.Until(ctx, probe, watchProgress("gitlab", logger))

		// Assert
		require.NoError(t, err)
		line := func(attempt float64) map[string]any {
			return map[string]any{
				"@level": "debug", "@message": sentence, ProgressKey: sentence, AttemptKey: attempt,
				"trace.id": spanTraceID, "span.id": spanSpanID,
			}
		}
		assert.Equal(t, []map[string]any{line(1), line(2)}, hclogLines(t, buf.String()))
	})
}
