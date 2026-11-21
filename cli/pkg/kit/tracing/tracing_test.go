package tracing

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestEnabled(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		want     bool
	}{
		{name: "unset is off"},
		{name: "none is off", exporter: "none"},
		{name: "an exporter is on", exporter: "otlp", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(ExporterEnv, tt.exporter)

			// Act
			got := Enabled()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSetup(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		wantSDK  bool
		wantErr  bool
	}{
		{name: "off leaves the no-op provider, no relay", exporter: "none"},
		{name: "an exporter installs the SDK provider and a relay", exporter: "console", wantSDK: true},
		{name: "an unknown exporter", exporter: "carrier-pigeon", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(ExporterEnv, tt.exporter)
			previous := otel.GetTracerProvider()
			t.Cleanup(func() { otel.SetTracerProvider(previous) })

			// Act
			shutdown, relay, err := Setup(t.Context(), "hecate", "1.0.0")

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			_, isSDK := otel.GetTracerProvider().(*sdktrace.TracerProvider)
			assert.Equal(t, tt.wantSDK, isSDK)
			assert.Equal(t, tt.wantSDK, relay != nil)
			assert.ElementsMatch(t, []string{"traceparent", "tracestate", "baggage"}, otel.GetTextMapPropagator().Fields())
			require.NoError(t, shutdown(t.Context()))
		})
	}
}

// collector is an OTLP TraceService that keeps what it receives.
type collector struct {
	coltracepb.UnimplementedTraceServiceServer
	mu    sync.Mutex
	spans []*tracepb.Span
}

func (c *collector) Export(_ context.Context, req *coltracepb.ExportTraceServiceRequest) (*coltracepb.ExportTraceServiceResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, rs := range req.GetResourceSpans() {
		for _, ss := range rs.GetScopeSpans() {
			c.spans = append(c.spans, ss.GetSpans()...)
		}
	}
	return &coltracepb.ExportTraceServiceResponse{}, nil
}

func (c *collector) names() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	names := make([]string, 0, len(c.spans))
	for _, s := range c.spans {
		names = append(names, s.GetName())
	}
	return names
}

func TestRelayed(t *testing.T) {
	// Arrange
	previous := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	listener := bufconn.Listen(1 << 20)
	server, received := grpc.NewServer(), &collector{}
	coltracepb.RegisterTraceServiceServer(server, received)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	// Act
	shutdown, err := Relayed(t.Context(), conn, "acme-plugin")
	require.NoError(t, err)
	_, span := otel.Tracer("test").Start(t.Context(), "operation")
	span.End()

	// Assert
	assert.Equal(t, []string{"operation"}, received.names(), "exported as it ended, before any flush")
	assert.ElementsMatch(t, []string{"traceparent", "tracestate", "baggage"}, otel.GetTextMapPropagator().Fields())
	require.NoError(t, shutdown(t.Context()))
}

func TestHTTPClient(t *testing.T) {
	tests := []struct {
		name        string
		base        *http.Client
		wantTimeout time.Duration
	}{
		{name: "the default client"},
		{name: "keeps the base client's settings", base: &http.Client{Timeout: 3 * time.Second}, wantTimeout: 3 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			base := tt.base

			// Act
			got := HTTPClient(base)

			// Assert
			assert.IsType(t, &otelhttp.Transport{}, got.Transport)
			assert.Equal(t, tt.wantTimeout, got.Timeout)
			if base != nil {
				assert.Nil(t, base.Transport, "the base client is left as it was")
			}
		})
	}
}
