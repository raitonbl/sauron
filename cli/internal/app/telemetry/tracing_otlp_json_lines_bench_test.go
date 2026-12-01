package telemetry

import (
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

func BenchmarkOTLPJSONLine(b *testing.B) {
	data := benchmarkTracesData()
	line, err := otlpJSONLine(data)
	require.NoError(b, err)
	traceID := data.ResourceSpans[0].ScopeSpans[0].Spans[0].TraceId
	require.Contains(b, string(line), hex.EncodeToString(traceID))
	for b.Loop() {
		_, _ = otlpJSONLine(data)
	}
}

func benchmarkTracesData() *tracepb.TracesData {
	attrs := func(n int) []*commonpb.KeyValue {
		out := make([]*commonpb.KeyValue, n)
		for i := range out {
			out[i] = &commonpb.KeyValue{Key: fmt.Sprintf("key.%d", i), Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: fmt.Sprintf("value-%d", i)}}}
		}
		return out
	}
	str := func(k, v string) *commonpb.KeyValue {
		return &commonpb.KeyValue{Key: k, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: v}}}
	}
	return &tracepb.TracesData{ResourceSpans: []*tracepb.ResourceSpans{{
		Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{str("service.name", "sauron"), str("service.version", "1.0.0")}},
		ScopeSpans: []*tracepb.ScopeSpans{{
			Scope: &commonpb.InstrumentationScope{Name: "sauron"},
			Spans: []*tracepb.Span{{
				TraceId:           []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
				SpanId:            []byte{1, 2, 3, 4, 5, 6, 7, 8},
				ParentSpanId:      []byte{8, 7, 6, 5, 4, 3, 2, 1},
				Name:              "scenario",
				Kind:              tracepb.Span_SPAN_KIND_INTERNAL,
				StartTimeUnixNano: 1700000000000000000,
				EndTimeUnixNano:   1700000001000000000,
				Attributes:        attrs(8),
				Events:            []*tracepb.Span_Event{{TimeUnixNano: 1700000000500000000, Name: "event", Attributes: attrs(2)}},
			}},
		}},
	}}}
}
