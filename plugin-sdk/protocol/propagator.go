package protocol

import (
	"go.opentelemetry.io/otel/propagation"
)

// Propagator is the W3C trace-context and baggage propagator, the one both sides of a
// call use so that a plugin's spans continue Hecate's trace.
func Propagator() propagation.TextMapPropagator {
	return propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
}
