package telemetry

import sdktrace "go.opentelemetry.io/otel/sdk/trace"

// A relayed plugin span ends on every processor, so it reaches the files and the console as
// Sauron's own do.
type broadcastingSpanProcessor []sdktrace.SpanProcessor

func (b broadcastingSpanProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	for _, p := range b {
		p.OnEnd(s)
	}
}
