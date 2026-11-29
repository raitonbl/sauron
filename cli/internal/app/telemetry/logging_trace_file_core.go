package telemetry

import (
	"fmt"

	"go.elastic.co/ecszap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const traceIDKey = "trace.id"

// traceFileLogCore writes each line, as ECS, to the logs.jsonl that router picks by the line's
// trace.id. mask's secrets are masked in each string of the encoded line, so in the message and
// in every field.
type traceFileLogCore struct {
	zapcore.LevelEnabler
	enc     zapcore.Encoder
	router  *TraceFileRouter
	mask    *config.SecretMask
	traceID string
}

func newTraceFileLogCore(router *TraceFileRouter, level zapcore.LevelEnabler, mask *config.SecretMask) zapcore.Core {
	enc := zapcore.NewJSONEncoder(ecszap.NewDefaultEncoderConfig().ToZapCoreEncoderConfig())
	return ecszap.WrapCore(traceFileLogCore{LevelEnabler: level, enc: enc, router: router, mask: mask})
}

func (c traceFileLogCore) With(fields []zapcore.Field) zapcore.Core {
	c.enc = c.enc.Clone()
	for _, f := range fields {
		f.AddTo(c.enc)
	}
	c.traceID = c.traceIDOf(c.traceID, fields)
	return c
}

func (c traceFileLogCore) Check(ent zapcore.Entry, ce *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(ent.Level) {
		return ce.AddCore(ent, c)
	}
	return ce
}

func (c traceFileLogCore) Write(ent zapcore.Entry, fields []zapcore.Field) error {
	buf, err := c.enc.Clone().EncodeEntry(ent, fields)
	if err != nil {
		return fmt.Errorf("telemetry: log: %w", err)
	}
	defer buf.Free()
	c.router.writeLog(c.traceIDOf(c.traceID, fields), []byte(maskJSONStrings(buf.String(), c.mask)))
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
