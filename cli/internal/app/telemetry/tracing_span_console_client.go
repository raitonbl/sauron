package telemetry

import (
	"context"
	"fmt"
	"io"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

// spanConsoleClient is the otlptrace.Client that writes each span as one line of OTLP JSON to
// out, the command's error output.
type spanConsoleClient struct {
	out io.Writer
}

func newSpanConsoleClient(out io.Writer) spanConsoleClient {
	return spanConsoleClient{out: out}
}

func (spanConsoleClient) Start(context.Context) error { return nil }

func (spanConsoleClient) Stop(context.Context) error { return nil }

func (c spanConsoleClient) UploadTraces(_ context.Context, spans []*tracepb.ResourceSpans) error {
	return writeOTLPJSONLines(spans, func(_ *tracepb.Span, line []byte) error {
		if _, err := c.out.Write(line); err != nil {
			return fmt.Errorf("telemetry: console: %w", err)
		}
		return nil
	})
}
