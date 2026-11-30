package telemetry

import (
	"context"
	"encoding/hex"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

// Each span's line is written whole as the span is uploaded, so a file is complete without a
// Shutdown.
type spanFileClient struct {
	router *TraceFileRouter
}

func newSpanFileClient(router *TraceFileRouter) spanFileClient {
	return spanFileClient{router: router}
}

func (spanFileClient) Start(context.Context) error { return nil }

func (spanFileClient) Stop(context.Context) error { return nil }

func (c spanFileClient) UploadTraces(_ context.Context, spans []*tracepb.ResourceSpans) error {
	return writeOTLPJSONLines(spans, func(s *tracepb.Span, line []byte) error {
		c.router.writeSpan(hex.EncodeToString(s.GetTraceId()), line)
		return nil
	})
}
