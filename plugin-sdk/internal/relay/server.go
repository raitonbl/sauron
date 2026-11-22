package relay

import (
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc/filters"
	"google.golang.org/grpc/stats"
)

// ServerHandler records a span of the global provider per call a plugin serves,
// continuing the caller's trace. It leaves out go-plugin's own services (controller,
// broker, stdio): they are plumbing, and the controller's Shutdown arrives after the
// trace relay is closed.
func ServerHandler() stats.Handler {
	return otelgrpc.NewServerHandler(otelgrpc.WithFilter(filters.Not(filters.ServicePrefix("plugin."))))
}
