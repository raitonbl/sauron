package telemetry

import sdktrace "go.opentelemetry.io/otel/sdk/trace"

// broadcastingSpanProcessor ends each relayed span on every processor the provider has, so a
// plugin's span reaches the files and the remote exporter as Sauron's own do.
type broadcastingSpanProcessor []sdktrace.SpanProcessor

func (b broadcastingSpanProcessor) OnEnd(s sdktrace.ReadOnlySpan) {
	for _, p := range b {
		p.OnEnd(s)
	}
}
