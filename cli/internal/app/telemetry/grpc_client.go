package telemetry

import (
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc/filters"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/stats"

	"github.com/delfimarime/sauron/plugin-sdk/protocol"
)

// operations leaves out go-plugin's own services (controller, broker, stdio): they are
// plumbing, and the controller's Shutdown arrives after the trace relay is closed.
var operations = filters.Not(filters.ServicePrefix("plugin."))

func GRPCClientHandler(tp trace.TracerProvider) stats.Handler {
	return otelgrpc.NewClientHandler(otelgrpc.WithFilter(operations),
		otelgrpc.WithTracerProvider(tp), otelgrpc.WithPropagators(protocol.Propagator()))
}
