package telemetry

import (
	"encoding/json"
	"fmt"
	"strings"

	"go.elastic.co/ecszap"
	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

const traceIDKey = "trace.id"

// traceFileLogCore writes each line, as ECS, to the logs.jsonl that router picks by the line's
// trace.id. The configuration's secrets are masked in each string of the encoded line, so in the
// message and in every field.
type traceFileLogCore struct {
	zapcore.LevelEnabler
	enc     zapcore.Encoder
	router  *TraceFileRouter
	mask    config.SecretMask
	traceID string
}

func newTraceFileLogCore(router *TraceFileRouter, level zapcore.LevelEnabler, mask config.SecretMask) zapcore.Core {
	enc := zapcore.NewJSONEncoder(ecszap.NewDefaultEncoderConfig().ToZapCoreEncoderConfig())
	return ecszap.WrapCore(traceFileLogCore{LevelEnabler: level, enc: enc, router: router, mask: mask})
}

func (c traceFileLogCore) With(fields []zapcore.Field) zapcore.Core {
	c.enc = c.enc.Clone()
	for _, f := range fields {
		f.AddTo(c.enc)
	}
	c.traceID = traceIDOf(c.traceID, fields)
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
	c.router.writeLog(traceIDOf(c.traceID, fields), []byte(maskJSONStrings(buf.String(), c.mask)))
	return nil
}

// maskJSONStrings masks each string of the JSON line as it reads unescaped: the encoder escapes
// a secret's quote, backslash or control character, so the escaped line no longer holds it.
func maskJSONStrings(line string, mask config.SecretMask) string {
	var b strings.Builder
	for {
		start := strings.IndexByte(line, '"')
		if start < 0 {
			b.WriteString(line)
			return b.String()
		}
		end := start + 1
		for line[end] != '"' {
			if line[end] == '\\' {
				end++
			}
			end++
		}
		b.WriteString(line[:start])
		literal := line[start : end+1]
		text := literal[1 : len(literal)-1]
		if strings.ContainsRune(text, '\\') {
			_ = json.Unmarshal([]byte(literal), &text) // the encoder wrote valid JSON
		}
		if masked := mask.Mask(text); masked != text {
			quoted, _ := json.Marshal(masked) // a string always marshals
			literal = string(quoted)
		}
		b.WriteString(literal)
		line = line[end+1:]
	}
}

func (traceFileLogCore) Sync() error { return nil }

func traceIDOf(current string, fields []zapcore.Field) string {
	for _, f := range fields {
		if f.Key == traceIDKey && f.Type == zapcore.StringType {
			current = f.String
		}
	}
	return current
}
