package telemetry

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewExporter(t *testing.T) {
	// Arrange
	var stderr bytes.Buffer

	// Act
	got, err := newExporter(t.Context(), new(config.SecretMask), &stderr)

	// Assert
	require.NoError(t, err)
	assert.IsType(t, &otlptrace.Exporter{}, got)
	require.NoError(t, got.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{tracetest.SpanStub{Name: "run"}.Snapshot()}))
	assert.Contains(t, stderr.String(), `"name":"run"`)
	require.NoError(t, got.Shutdown(t.Context()))
}

func TestEnabled(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		want     bool
	}{
		{name: "unset is off"},
		{name: "none is off", exporter: "none"},
		{name: "otlp is ignored", exporter: "otlp"},
		{name: "an unknown value is ignored", exporter: "carrier-pigeon"},
		{name: "console is on", exporter: "console", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(exporterEnv, tt.exporter)

			// Act
			got := enabled()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewProcessor(t *testing.T) {
	// Arrange
	t.Setenv(exporterEnv, "console")

	// Act
	processor, err := newProcessor(t.Context(), new(config.SecretMask), io.Discard)

	// Assert
	require.NoError(t, err)
	require.NoError(t, processor.Shutdown(t.Context()))
}

// TestNewExporterMasksConsoleSpans adds each secret to the mask once the exporter is built.
func TestNewExporterMasksConsoleSpans(t *testing.T) {
	traceID, err := trace.TraceIDFromHex(scenarioTraceID)
	require.NoError(t, err)
	spanID, err := trace.SpanIDFromHex("00f067aa0ba902b7")
	require.NoError(t, err)
	stub := func(attrs []attribute.KeyValue, events []sdktrace.Event) tracetest.SpanStub {
		return tracetest.SpanStub{
			Name:        "push",
			SpanContext: trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: spanID}),
			Attributes:  attrs,
			Events:      events,
		}
	}
	tests := []struct {
		name   string
		secret string
		span   tracetest.SpanStub
		// wantAttributes and wantEventAttributes are the attributes of the span printed first and of
		// its one event, if it has one.
		wantAttributes      map[string]any
		wantEventAttributes map[string]any
	}{
		{
			name:           "a known secret in an attribute is masked",
			secret:         knownSecret,
			span:           stub([]attribute.KeyValue{attribute.String("detail", "token="+knownSecret)}, nil),
			wantAttributes: map[string]any{"detail": "token=***"},
		},
		{
			name:   "a known secret in an event is masked",
			secret: knownSecret,
			span: stub(nil, []sdktrace.Event{{
				Name:       "exception",
				Attributes: []attribute.KeyValue{attribute.String("exception.message", "push with "+knownSecret+" refused")},
			}}),
			wantAttributes:      map[string]any{},
			wantEventAttributes: map[string]any{"exception.message": "push with *** refused"},
		},
		{
			name: "with no secrets configured the span is unchanged",
			span: stub([]attribute.KeyValue{attribute.String("detail", "token="+knownSecret)}, []sdktrace.Event{{
				Name:       "exception",
				Attributes: []attribute.KeyValue{attribute.String("exception.message", "push with "+knownSecret+" refused")},
			}}),
			wantAttributes:      map[string]any{"detail": "token=" + knownSecret},
			wantEventAttributes: map[string]any{"exception.message": "push with " + knownSecret + " refused"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(exporterEnv, "console")
			var stderr bytes.Buffer
			mask := new(config.SecretMask)
			exporter, err := newExporter(t.Context(), mask, &stderr)
			require.NoError(t, err)
			mask.Add(tt.secret)
			t.Cleanup(func() { assert.NoError(t, exporter.Shutdown(context.WithoutCancel(t.Context()))) })

			// Act
			err = exporter.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{tt.span.Snapshot(), tracetest.SpanStub{
				Name:        "run",
				SpanContext: trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: trace.SpanID{1}}),
			}.Snapshot()})

			// Assert
			require.NoError(t, err)
			var spans []*tracepb.Span
			for line := range bytes.Lines(stderr.Bytes()) {
				spans = append(spans, otlpSpanOf(t, line))
			}
			require.Len(t, spans, 2, "one span per line: %s", stderr.String())
			assert.Equal(t, []string{"push", "run"}, []string{spans[0].GetName(), spans[1].GetName()})
			assert.Equal(t, traceID[:], spans[0].GetTraceId())
			assert.Equal(t, spanID[:], spans[0].GetSpanId())
			assert.Equal(t, tt.wantAttributes, attributesOf(spans[0].GetAttributes()))
			require.Len(t, spans[0].GetEvents(), len(tt.span.Events))
			if len(tt.span.Events) > 0 {
				assert.Equal(t, tt.wantEventAttributes, attributesOf(spans[0].GetEvents()[0].GetAttributes()))
			}
		})
	}
}
