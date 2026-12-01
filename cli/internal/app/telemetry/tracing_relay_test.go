package telemetry

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

var (
	relayTraceID = []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	relaySpanID  = []byte{1, 1, 1, 1, 1, 1, 1, 1}
	relayParent  = []byte{2, 2, 2, 2, 2, 2, 2, 2}
)

func str(v string) *commonpb.AnyValue {
	return &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: v}}
}

func relayed(spans ...*tracepb.Span) []*tracepb.ResourceSpans {
	return []*tracepb.ResourceSpans{{
		Resource:   &resourcepb.Resource{Attributes: []*commonpb.KeyValue{{Key: "service.name", Value: str("acme-plugin")}}},
		ScopeSpans: []*tracepb.ScopeSpans{{Scope: &commonpb.InstrumentationScope{Name: "otelgrpc", Version: "0.72.0"}, Spans: spans}},
	}}
}

func TestRelayInto(t *testing.T) {
	start := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		spans   []*tracepb.ResourceSpans
		check   func(t *testing.T, got tracetest.SpanStub)
		wantErr error
	}{
		{
			name: "a span keeps its identity, place in the trace and timing",
			spans: relayed(&tracepb.Span{
				TraceId: relayTraceID, SpanId: relaySpanID, ParentSpanId: relayParent, Flags: 0x301,
				Name: "/acme.registry.v1.RegistryService/ImageShouldExist", Kind: tracepb.Span_SPAN_KIND_SERVER,
				StartTimeUnixNano: uint64(start.UnixNano()), EndTimeUnixNano: uint64(start.Add(time.Second).UnixNano()),
				Status: &tracepb.Status{Code: tracepb.Status_STATUS_CODE_ERROR, Message: "boom"},
			}),
			check: func(t *testing.T, got tracetest.SpanStub) {
				assert.Equal(t, "/acme.registry.v1.RegistryService/ImageShouldExist", got.Name)
				assert.Equal(t, trace.TraceID(relayTraceID), got.SpanContext.TraceID())
				assert.Equal(t, trace.SpanID(relaySpanID), got.SpanContext.SpanID())
				assert.True(t, got.SpanContext.IsSampled())
				assert.Equal(t, trace.SpanID(relayParent), got.Parent.SpanID())
				assert.True(t, got.Parent.IsRemote(), "the parent is Sauron's")
				assert.Equal(t, trace.SpanKindServer, got.SpanKind)
				assert.Equal(t, time.Second, got.EndTime.Sub(got.StartTime))
				assert.Equal(t, sdktrace.Status{Code: codes.Error, Description: "boom"}, got.Status)
				assert.Equal(t, "acme-plugin", attrOf(got.Resource.Attributes(), "service.name").AsString())
				assert.Equal(t, "otelgrpc", got.InstrumentationScope.Name)
			},
		},
		{
			name: "attributes keep their type, and what attributes cannot hold becomes a string",
			spans: relayed(&tracepb.Span{TraceId: relayTraceID, SpanId: relaySpanID, Attributes: []*commonpb.KeyValue{
				{Key: "s", Value: str("x")},
				{Key: "i", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: 7}}},
				{Key: "b", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_BoolValue{BoolValue: true}}},
				{Key: "a", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_ArrayValue{ArrayValue: &commonpb.ArrayValue{Values: []*commonpb.AnyValue{str("x"), str("y")}}}}},
				{Key: "bytes", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_BytesValue{BytesValue: []byte("hi")}}},
			}}),
			check: func(t *testing.T, got tracetest.SpanStub) {
				assert.Equal(t, "x", attrOf(got.Attributes, "s").AsString())
				assert.Equal(t, int64(7), attrOf(got.Attributes, "i").AsInt64())
				assert.True(t, attrOf(got.Attributes, "b").AsBool())
				assert.Equal(t, []string{"x", "y"}, attrOf(got.Attributes, "a").AsStringSlice())
				assert.Equal(t, "aGk=", attrOf(got.Attributes, "bytes").AsString())
			},
		},
		{
			name:    "a malformed id is rejected",
			spans:   relayed(&tracepb.Span{TraceId: []byte{1}, SpanId: relaySpanID}),
			wantErr: errMalformedSpanID,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			exporter := tracetest.NewInMemoryExporter()
			relay := relayInto(broadcastingSpanProcessor{sdktrace.NewSimpleSpanProcessor(exporter)})

			// Act
			err := relay(t.Context(), tt.spans)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, exporter.GetSpans())
				return
			}
			require.NoError(t, err)
			got := exporter.GetSpans()
			require.Len(t, got, 1)
			tt.check(t, got[0])
		})
	}
}

func attrOf(attrs []attribute.KeyValue, key string) attribute.Value {
	for _, kv := range attrs {
		if string(kv.Key) == key {
			return kv.Value
		}
	}
	return attribute.Value{}
}
