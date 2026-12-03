package telemetry

import (
	"fmt"
	"math"

	"go.elastic.co/ecszap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/plugin-sdk/extension"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const traceIDKey = "trace.id"

// Writes each line at fileLevel to the logs.jsonl the router picks by the line's trace.id, masked in
// the message and in every field. A progress line, at any level, is also handed to the router.
type traceFileLogCore struct {
	fileLevel zapcore.LevelEnabler
	enc       zapcore.Encoder
	router    *TraceFileRouter
	mask      *config.SecretMask
	traceID   string
}

func newTraceFileLogCore(router *TraceFileRouter, level zapcore.LevelEnabler, mask *config.SecretMask) zapcore.Core {
	enc := zapcore.NewJSONEncoder(ecszap.NewDefaultEncoderConfig().ToZapCoreEncoderConfig())
	return ecszap.WrapCore(traceFileLogCore{fileLevel: level, enc: enc, router: router, mask: mask})
}

func (c traceFileLogCore) With(fields []zapcore.Field) zapcore.Core {
	c.enc = c.enc.Clone()
	for _, f := range fields {
		f.AddTo(c.enc)
	}
	c.traceID = c.traceIDOf(c.traceID, fields)
	return c
}

// Every level, since only Write sees whether a line is progress.
func (traceFileLogCore) Enabled(zapcore.Level) bool { return true }

func (c traceFileLogCore) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	return ce.AddCore(ent, c)
}

func (c traceFileLogCore) Write(ent zapcore.Entry, fields []zapcore.Field) error {
	traceID := c.traceIDOf(c.traceID, fields)
	if message, attempt, ok := progressOf(fields); ok {
		c.router.reportProgress(traceID, message, attempt)
	}
	if !c.fileLevel.Enabled(ent.Level) {
		return nil
	}
	buf, err := c.enc.Clone().EncodeEntry(ent, fields)
	if err != nil {
		return fmt.Errorf("telemetry: log: %w", err)
	}
	defer buf.Free()
	c.router.writeLog(traceID, []byte(maskJSONStrings(buf.String(), c.mask)))
	return nil
}

func (traceFileLogCore) Sync() error { return nil }

func (c traceFileLogCore) traceIDOf(current string, fields []zapcore.Field) string {
	for _, f := range fields {
		if f.Key == traceIDKey && f.Type == zapcore.StringType {
			current = f.String
		}
	}
	return current
}

// A plugin's attempt arrives as a float64, the number type go-plugin reads a plugin's lines with.
func progressOf(fields []zapcore.Field) (message string, attempt int, ok bool) {
	var hasMessage, hasAttempt bool
	for _, f := range fields {
		switch {
		case f.Key == extension.ProgressKey && f.Type == zapcore.StringType:
			message, hasMessage = f.String, true
		case f.Key == extension.AttemptKey && f.Type == zapcore.Int64Type:
			attempt, hasAttempt = int(f.Integer), true
		case f.Key == extension.AttemptKey && f.Type == zapcore.Float64Type:
			attempt, hasAttempt = int(math.Float64frombits(uint64(f.Integer))), true
		}
	}
	return message, attempt, hasMessage && hasAttempt
}
