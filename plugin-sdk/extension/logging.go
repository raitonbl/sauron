package extension

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
)

// timeFormatJSON is hclog's TimeFormatJSON, the layout go-plugin parses @timestamp with.
const timeFormatJSON = "2006-01-02T15:04:05.000000Z07:00"

// stderrHandler is the process's one handler on stderr, so two lines never interleave. It
// holds the stderr of package init: go-plugin's Serve later swaps os.Stderr for a pipe Sauron
// discards.
var stderrHandler = newHCLogHandler(os.Stderr)

// Logger writes to stderr, which Sauron reads: a line carries the trace and span of
// ctx's span, so Sauron files it with the scenario of the call ctx belongs to. Sauron
// drops the lines below its own log level.
func Logger(ctx context.Context) *slog.Logger {
	return newLogger(ctx, stderrHandler)
}

// A log line that carries ProgressKey, a sentence, and AttemptKey, a number, is a step's
// progress: Sauron shows the latest on the step that logged it, at any log level.
const (
	ProgressKey = "progress"
	AttemptKey  = "attempt"
)

// WatchProgress logs, at debug, each probe that keeps a watch waiting as a progress line:
// "Waiting for <waitingFor>: <what the probe still waits for>".
func WatchProgress(waitingFor string) watch.Option {
	return watchProgress(waitingFor, Logger)
}

func watchProgress(waitingFor string, logger func(context.Context) *slog.Logger) watch.Option {
	return watch.WithProgress(func(ctx context.Context, attempt int, pending string) {
		sentence := "Waiting for " + waitingFor + ": " + pending
		logger(ctx).DebugContext(ctx, sentence, ProgressKey, sentence, AttemptKey, attempt)
	})
}

// newLogger binds the ids of ctx's span; the ctx a line is later logged with is not read.
func newLogger(ctx context.Context, h slog.Handler) *slog.Logger {
	logger := slog.New(h)
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return logger
	}
	return logger.With("trace.id", sc.TraceID().String(), "span.id", sc.SpanID().String())
}

// newHCLogHandler writes hclog's JSON lines, the format go-plugin parses a plugin's
// stderr with.
func newHCLogHandler(w io.Writer) slog.Handler {
	return hclogHandler{Handler: slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: hclogAttr})}
}

// hclogHandler tells an author's top-level attributes from slog's own time, level and
// message, which ReplaceAttr is handed alike.
type hclogHandler struct {
	slog.Handler
	grouped bool
}

func (h hclogHandler) Handle(ctx context.Context, r slog.Record) error {
	if !h.grouped {
		r = authoredRecord(r)
	}
	if err := h.Handler.Handle(ctx, r); err != nil {
		return fmt.Errorf("extension: log: %w", err)
	}
	return nil
}

func authoredRecord(r slog.Record) slog.Record {
	authored := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		authored.AddAttrs(authorAttr(a))
		return true
	})
	return authored
}

func (h hclogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if !h.grouped {
		attrs = authorAttrs(attrs)
	}
	return hclogHandler{Handler: h.Handler.WithAttrs(attrs), grouped: h.grouped}
}

func (h hclogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return hclogHandler{Handler: h.Handler.WithGroup(name), grouped: true}
}

func authorAttrs(attrs []slog.Attr) []slog.Attr {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = authorAttr(a)
	}
	return out
}

// authorAttr turns a top-level attribute hclogAttr would take for slog's own into raw JSON,
// written the same; an inline group's attributes are at the top level too.
func authorAttr(a slog.Attr) slog.Attr {
	a.Value = a.Value.Resolve()
	if a.Value.Kind() == slog.KindGroup && a.Key == "" {
		return slog.Attr{Value: slog.GroupValue(authorAttrs(a.Value.Group())...)}
	}
	if _, builtIn := hclogBuiltIn(a); !builtIn {
		return a
	}
	raw, err := json.Marshal(a.Value.Any())
	if err != nil {
		return slog.String(a.Key, a.Value.String())
	}
	return slog.Any(a.Key, json.RawMessage(raw))
}

// hclogAttr renames slog's own time, level and message to go-plugin's keys and drops an
// author's attribute or group keyed as one of those: go-plugin panics when @level or
// @message is not a string. slog writes no group left empty.
func hclogAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) > 0 {
		if isHCLogKey(groups[0]) {
			return slog.Attr{}
		}
		return a
	}
	if renamed, builtIn := hclogBuiltIn(a); builtIn {
		return renamed
	}
	if isHCLogKey(a.Key) {
		return slog.Attr{}
	}
	return a
}

// hclogBuiltIn renames a when it has the key and the kind of value of slog's own time, level
// or message.
func hclogBuiltIn(a slog.Attr) (slog.Attr, bool) {
	switch a.Key {
	case slog.TimeKey:
		if t, ok := a.Value.Any().(time.Time); ok {
			return slog.String("@timestamp", t.Format(timeFormatJSON)), true
		}
	case slog.LevelKey:
		if level, ok := a.Value.Any().(slog.Level); ok {
			return slog.String("@level", hclogLevel(level)), true
		}
	case slog.MessageKey:
		if a.Value.Kind() == slog.KindString {
			return slog.String("@message", a.Value.String()), true
		}
	}
	return a, false
}

func isHCLogKey(key string) bool {
	return key == "@timestamp" || key == "@level" || key == "@message"
}

func hclogLevel(level slog.Level) string {
	switch {
	case level < slog.LevelInfo:
		return "debug"
	case level < slog.LevelWarn:
		return "info"
	case level < slog.LevelError:
		return "warn"
	default:
		return "error"
	}
}
