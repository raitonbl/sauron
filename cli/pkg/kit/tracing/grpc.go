package tracing

import (
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc/filters"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/stats"
)

// operations leaves out go-plugin's own services (controller, broker, stdio): they are
// plumbing, and the controller's Shutdown arrives after the trace relay is closed.
var operations = filters.Not(filters.ServicePrefix("plugin."))

// GRPCServerHandler records a span of the global provider per call a plugin serves,
// continuing the caller's trace.
func GRPCServerHandler() stats.Handler {
	return otelgrpc.NewServerHandler(otelgrpc.WithFilter(operations))
}

// GRPCClientHandler records a span of tp per call Hecate makes to a plugin, sending the
// trace context along.
func GRPCClientHandler(tp trace.TracerProvider) stats.Handler {
	return otelgrpc.NewClientHandler(otelgrpc.WithFilter(operations),
		otelgrpc.WithTracerProvider(tp), otelgrpc.WithPropagators(Propagator()))
}
