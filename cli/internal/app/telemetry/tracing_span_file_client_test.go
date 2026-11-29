package telemetry

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

func TestSpanFileClient(t *testing.T) {
	pluginSpanID := []byte{1, 1, 1, 1, 1, 1, 1, 1}
	tests := []struct {
		name string
		act  func(t *testing.T, tracer trace.Tracer, processor sdktrace.SpanProcessor, router *TraceFileRouter, root string)
		// want is the spans' names of each folder's traces.jsonl, by folder under root, read
		// before anything is shut down.
		want map[string][]string
		// check looks further at the spans written under root.
		check func(t *testing.T, root string)
	}{
		{
			name: "the run's root span lands in the run's file",
			act: func(t *testing.T, tracer trace.Tracer, _ sdktrace.SpanProcessor, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				endSpan(t, tracer, "run")
			},
			want:  map[string][]string{".": {"run"}},
			check: func(*testing.T, string) {},
		},
		{
			name: "a scenario's spans land in its file, a child naming its parent by hex id",
			act: func(t *testing.T, tracer trace.Tracer, _ sdktrace.SpanProcessor, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				child, end, _ := openScenario(t, tracer, router, root, "scenario", "s1")
				child("step")
				end()
			},
			want: map[string][]string{"s1": {"step", "scenario"}, ".": nil},
			check: func(t *testing.T, root string) {
				spans := spansIn(t, filepath.Join(root, "s1", "traces.jsonl"))
				require.Len(t, spans, 2)
				step, scenario := spans[0], spans[1]
				assert.Equal(t, scenario.GetTraceId(), step.GetTraceId())
				assert.Equal(t, scenario.GetSpanId(), step.GetParentSpanId())
				assert.Empty(t, scenario.GetParentSpanId())
			},
		},
		{
			name: "a relayed plugin span lands in its scenario's file",
			act: func(t *testing.T, tracer trace.Tracer, processor sdktrace.SpanProcessor, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				ctx, scenario := tracer.Start(t.Context(), "scenario")
				sc := scenario.SpanContext()
				require.NoError(t, router.Open(sc.TraceID().String(), filepath.Join(root, "s1")))
				traceID, parentID := sc.TraceID(), sc.SpanID()
				require.NoError(t, relayInto(broadcastingSpanProcessor{processor})(ctx, relayed(&tracepb.Span{
					TraceId: traceID[:], SpanId: pluginSpanID, ParentSpanId: parentID[:],
					Name: "/acme.registry.v1.RegistryService/ImageShouldExist", Kind: tracepb.Span_SPAN_KIND_SERVER,
				})))
				scenario.End()
			},
			want: map[string][]string{"s1": {"/acme.registry.v1.RegistryService/ImageShouldExist", "scenario"}, ".": nil},
			check: func(t *testing.T, root string) {
				spans := spansIn(t, filepath.Join(root, "s1", "traces.jsonl"))
				require.Len(t, spans, 2)
				assert.Equal(t, pluginSpanID, spans[0].GetSpanId())
				assert.Equal(t, spans[1].GetSpanId(), spans[0].GetParentSpanId())
				assert.Equal(t, tracepb.Span_SPAN_KIND_SERVER, spans[0].GetKind())
			},
		},
		{
			name: "a span OTLP JSON cannot hold fails its upload, the others land",
			act: func(t *testing.T, _ trace.Tracer, _ sdktrace.SpanProcessor, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				err := newSpanFileClient(router).UploadTraces(t.Context(), relayed(
					&tracepb.Span{TraceId: relayTraceID, SpanId: relaySpanID, Name: "not UTF-8 \xff"},
					&tracepb.Span{TraceId: relayTraceID, SpanId: relayParent, Name: "plugin-op"},
				))
				assert.ErrorContains(t, err, "telemetry: span:")
			},
			want:  map[string][]string{".": {"plugin-op"}},
			check: func(*testing.T, string) {},
		},
		{
			name: "a span keeps its kind, attributes, events and status",
			act: func(t *testing.T, tracer trace.Tracer, _ sdktrace.SpanProcessor, router *TraceFileRouter, root string) {
				require.NoError(t, router.Open("", root))
				_, span := tracer.Start(t.Context(), "GET", trace.WithSpanKind(trace.SpanKindClient),
					trace.WithAttributes(attribute.Int("http.response.status_code", 401), attribute.String("url.full", "https://gitlab.local/api/v4/projects")))
				End(span, errors.New("gitlab: 401"))
			},
			want: map[string][]string{".": {"GET"}},
			check: func(t *testing.T, root string) {
				spans := spansIn(t, filepath.Join(root, "traces.jsonl"))
				require.Len(t, spans, 1)
				got := spans[0]
				assert.Equal(t, tracepb.Span_SPAN_KIND_CLIENT, got.GetKind())
				assert.Equal(t, tracepb.Status_STATUS_CODE_ERROR, got.GetStatus().GetCode())
				assert.Equal(t, "gitlab: 401", got.GetStatus().GetMessage())
				assert.Equal(t, map[string]any{"http.response.status_code": int64(401), "url.full": "https://gitlab.local/api/v4/projects"}, attributesOf(got.GetAttributes()))
				require.Len(t, got.GetEvents(), 1)
				assert.Equal(t, "exception", got.GetEvents()[0].GetName())
				assert.NotZero(t, got.GetStartTimeUnixNano())
				assert.GreaterOrEqual(t, got.GetEndTimeUnixNano(), got.GetStartTimeUnixNano())
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			router := newTraceFileRouter()
			tracer, processor := newFileTracer(t, router)

			// Act
			tt.act(t, tracer, processor, router, root)

			// Assert
			for dir, want := range tt.want {
				assert.Equal(t, want, namesIn(t, filepath.Join(root, dir)), dir)
			}
			tt.check(t, root)
		})
	}
}
