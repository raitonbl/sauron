package telemetry

import (
	"encoding/json"
	"fmt"
	"strings"

	"go.uber.org/zap/zapcore"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// secretMaskingWriteSyncer masks the configuration's secrets in each encoded log line before
// writing it.
type secretMaskingWriteSyncer struct {
	zapcore.WriteSyncer
	mask config.SecretMask
}

func (w secretMaskingWriteSyncer) Write(line []byte) (int, error) {
	if _, err := w.WriteSyncer.Write([]byte(maskJSONStrings(string(line), w.mask))); err != nil {
		return 0, fmt.Errorf("telemetry: log: %w", err)
	}
	return len(line), nil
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
