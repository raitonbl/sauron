package telemetry

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	collectorpb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
)

func TestNewFxOptions(t *testing.T) {
	tests := []struct {
		name    string
		level   string
		wantMsg string
	}{
		{name: "provides the logger, the tracer and an http.client option", level: "error"},
		{name: "fails the graph on a bad level", level: "loud", wantMsg: "telemetry: log level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var (
				logger  *zap.Logger
				tracer  trace.Tracer
				options []func(*http.Client)
			)
			app := fx.New(fx.Supply(build, newConfiguration(tt.level)), NewFxOptions(), fx.Populate(&logger, &tracer), fx.Invoke(func(in struct {
				fx.In
				Options []func(*http.Client) `group:"http.client"`
			}) {
				options = in.Options
			}))

			// Act
			err := app.Err()

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, logger)
			assert.NotNil(t, tracer)
			assert.Len(t, options, 1)
		})
	}
}

// collector is an OTLP/HTTP collector of the spans' names it receives.
type collector struct {
	mu    sync.Mutex
	names []string
}

func newCollector(t *testing.T) (*collector, string) {
	t.Helper()
	c := &collector{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != "/v1/traces" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var req collectorpb.ExportTraceServiceRequest
		if err := proto.Unmarshal(body, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		c.mu.Lock()
		for _, rs := range req.GetResourceSpans() {
			for _, ss := range rs.GetScopeSpans() {
				for _, s := range ss.GetSpans() {
					c.names = append(c.names, s.GetName())
				}
			}
		}
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
		resp, _ := proto.Marshal(&collectorpb.ExportTraceServiceResponse{})
		_, _ = w.Write(resp)
	}))
	t.Cleanup(server.Close)
	return c, server.URL
}

func (c *collector) received() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.names
}

// otlpTo points the OTLP exporter at endpoint over HTTP, with exporter as the traces' exporter.
func otlpTo(t *testing.T, exporter, endpoint string) {
	t.Setenv(exporterEnv, exporter)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv(protocolEnv, "")
	t.Setenv(tracesProtocolEnv, "http/protobuf")
}

func TestWithTracing(t *testing.T) {
	t.Run("without it, a no-op provider and no relay, whatever the environment", func(t *testing.T) {
		// Arrange
		_, endpoint := newCollector(t)
		otlpTo(t, "otlp", endpoint)
		var graph struct {
			fx.In
			Provider trace.TracerProvider
			Relay    Relay
		}
		app := fx.New(fx.Supply(build, newConfiguration("error")), NewFxOptions(), fx.Populate(&graph))

		// Act
		err := app.Start(t.Context())

		// Assert
		require.NoError(t, err)
		_, isSDK := graph.Provider.(*sdktrace.TracerProvider)
		assert.False(t, isSDK)
		assert.Nil(t, graph.Relay)
		require.NoError(t, app.Stop(t.Context()))
	})

	tests := []struct {
		name     string
		exporter string
		// wantFile is the spans' names of the run's traces.jsonl, wantCollector those the collector received.
		wantFile      []string
		wantCollector []string
		wantMsg       string
	}{
		{name: "with it and no exporter, spans reach the files only", wantFile: []string{"plugin-op", "run"}},
		{name: "with it and none, spans reach the files only", exporter: "none", wantFile: []string{"plugin-op", "run"}},
		{
			name: "with it and otlp, spans and relayed spans reach the files and the collector", exporter: "otlp",
			wantFile: []string{"plugin-op", "run"}, wantCollector: []string{"plugin-op", "run"},
		},
		{name: "with it and an unknown exporter, the start fails", exporter: "carrier-pigeon", wantMsg: `OTEL_TRACES_EXPORTER="carrier-pigeon"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			received, endpoint := newCollector(t)
			otlpTo(t, tt.exporter, endpoint)
			root := t.TempDir()
			var graph struct {
				fx.In
				Tracer trace.Tracer
				Relay  Relay
				Router *TraceFileRouter
			}
			app := fx.New(fx.Supply(build, newConfiguration("error")), NewFxOptions(), WithTracing(), fx.Populate(&graph))
			require.NoError(t, app.Err())

			// Act
			err := app.Start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			require.NoError(t, graph.Router.Open("", root))
			require.NotNil(t, graph.Relay)
			require.NoError(t, graph.Relay(t.Context(), relayed(&tracepb.Span{TraceId: relayTraceID, SpanId: relaySpanID, Name: "plugin-op"})))
			_, span := graph.Tracer.Start(t.Context(), "run")
			span.End()
			require.NoError(t, app.Stop(t.Context()))
			assert.Equal(t, tt.wantFile, namesIn(t, root), "the run's file, complete once stopped")
			assert.ElementsMatch(t, tt.wantCollector, received.received())
		})
	}
}
