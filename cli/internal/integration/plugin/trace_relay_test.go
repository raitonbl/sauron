package plugin

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// relayedSpans is a telemetry.Relay that keeps the spans it receives.
type relayedSpans struct {
	mu    sync.Mutex
	spans []*tracepb.Span
}

func (r *relayedSpans) relay(_ context.Context, spans []*tracepb.ResourceSpans) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rs := range spans {
		for _, ss := range rs.GetScopeSpans() {
			r.spans = append(r.spans, ss.GetSpans()...)
		}
	}
	return nil
}

func (r *relayedSpans) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.spans))
	for _, s := range r.spans {
		names = append(names, s.GetName())
	}
	return names
}

func TestTraceRelayExport(t *testing.T) {
	spans := []*tracepb.ResourceSpans{{ScopeSpans: []*tracepb.ScopeSpans{{Spans: []*tracepb.Span{{Name: "op"}}}}}}
	tests := []struct {
		name     string
		relayErr error
		wantCode codes.Code
	}{
		{name: "relayed"},
		{name: "spans the relay rejects", relayErr: errors.New("malformed"), wantCode: codes.InvalidArgument},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got []*tracepb.ResourceSpans
			relay := traceRelay{relay: func(_ context.Context, s []*tracepb.ResourceSpans) error { got = s; return tt.relayErr }}

			// Act
			_, err := relay.Export(t.Context(), &coltracepb.ExportTraceServiceRequest{ResourceSpans: spans})

			// Assert
			assert.Equal(t, tt.wantCode, status.Code(err))
			assert.Equal(t, spans, got)
		})
	}
}
