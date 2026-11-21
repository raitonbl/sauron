package tracing

import (
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc/filters"
	"google.golang.org/grpc/stats"
)

// operations leaves out go-plugin's own services (controller, broker, stdio): they are
// plumbing, and the controller's Shutdown arrives after the trace relay is closed.
var operations = filters.Not(filters.ServicePrefix("plugin."))

// GRPCServerHandler records a span per call a plugin serves, continuing the caller's
// trace.
func GRPCServerHandler() stats.Handler {
	return otelgrpc.NewServerHandler(otelgrpc.WithFilter(operations))
}

// GRPCClientHandler records a span per call Hecate makes to a plugin, sending the trace
// context along.
func GRPCClientHandler() stats.Handler {
	return otelgrpc.NewClientHandler(otelgrpc.WithFilter(operations))
}
