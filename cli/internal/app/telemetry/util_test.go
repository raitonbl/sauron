package telemetry

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

var build = config.BuildInfo{Name: "sauron", Version: "0.0.1-SNAPSHOT"}

// newConfiguration returns the configuration that logs at level.
func newConfiguration(level string) config.Configuration {
	return config.Configuration{Log: config.Log{Level: level}}
}

// newFileTracer is a tracer whose spans are exported, as each ends, to the files router
// routes them to, and the processor a relay feeds.
func newFileTracer(t *testing.T, router *TraceFileRouter) (trace.Tracer, sdktrace.SpanProcessor) {
	t.Helper()
	exporter, err := otlptrace.New(t.Context(), newSpanFileClient(router))
	require.NoError(t, err)
	processor := sdktrace.NewSimpleSpanProcessor(exporter)
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(processor))
	// t.Context is canceled before the cleanup runs, which would skip the exporter's Stop.
	t.Cleanup(func() { assert.NoError(t, provider.Shutdown(context.WithoutCancel(t.Context()))) })
	return provider.Tracer("sauron"), processor
}

var (
	hexTraceID = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hexSpanID  = regexp.MustCompile(`^[0-9a-f]{16}$`)
)

// spansIn is every span of the traces.jsonl file at path, one per line, nil when the file
// is absent. It fails t unless each line is OTLP JSON a collector accepts: lowerCamelCase
// fields, hex ids, enums as numbers, one span per line.
func spansIn(t *testing.T, path string) []*tracepb.Span {
	t.Helper()
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	var spans []*tracepb.Span
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		spans = append(spans, otlpSpanOf(t, lines.Bytes()))
	}
	require.NoError(t, lines.Err())
	return spans
}

func otlpSpanOf(t *testing.T, line []byte) *tracepb.Span {
	t.Helper()
	var raw any
	require.NoError(t, json.Unmarshal(line, &raw), "a line is one JSON value: %s", line)
	idsToBase64(t, raw)
	asProtoJSON, err := json.Marshal(raw)
	require.NoError(t, err)
	var data tracepb.TracesData
	require.NoError(t, protojson.Unmarshal(asProtoJSON, &data), "OTLP JSON: %s", line)
	require.Len(t, data.GetResourceSpans(), 1, "one span per line: %s", line)
	require.Len(t, data.GetResourceSpans()[0].GetScopeSpans(), 1, "one span per line: %s", line)
	require.Len(t, data.GetResourceSpans()[0].GetScopeSpans()[0].GetSpans(), 1, "one span per line: %s", line)
	return data.GetResourceSpans()[0].GetScopeSpans()[0].GetSpans()[0]
}

// idsToBase64 checks OTLP JSON's hex ids and enums in v, and rewrites the ids as protojson
// reads bytes.
func idsToBase64(t *testing.T, v any) {
	switch v := v.(type) {
	case map[string]any:
		for key, value := range v {
			switch key {
			case "traceId":
				v[key] = hexToBase64(t, hexTraceID, value)
			case "spanId", "parentSpanId":
				v[key] = hexToBase64(t, hexSpanID, value)
			case "kind":
				assert.IsType(t, float64(0), value, "an enum is a number")
			default:
				idsToBase64(t, value)
			}
		}
	case []any:
		for _, value := range v {
			idsToBase64(t, value)
		}
	}
}

func hexToBase64(t *testing.T, format *regexp.Regexp, value any) string {
	id, ok := value.(string)
	require.True(t, ok, "an id is a string: %v", value)
	if id == "" {
		return ""
	}
	require.Regexp(t, format, id, "an id is lowercase hex")
	b, err := hex.DecodeString(id)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(b)
}

// namesIn is the name of each span of the traces.jsonl file in dir, in the order written.
func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	for _, s := range spansIn(t, filepath.Join(dir, "traces.jsonl")) {
		names = append(names, s.GetName())
	}
	return names
}

// attributesOf is kvs by key, each an int64 or a string.
func attributesOf(kvs []*commonpb.KeyValue) map[string]any {
	attrs := make(map[string]any, len(kvs))
	for _, kv := range kvs {
		switch v := kv.GetValue().GetValue().(type) {
		case *commonpb.AnyValue_IntValue:
			attrs[kv.GetKey()] = v.IntValue
		default:
			attrs[kv.GetKey()] = kv.GetValue().GetStringValue()
		}
	}
	return attrs
}
