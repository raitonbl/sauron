package plugin

import (
	"context"

	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
)

// traceRelay is the OTLP TraceService a plugin exports its spans to; Sauron sends them
// on with its own.
type traceRelay struct {
	coltracepb.UnimplementedTraceServiceServer
	relay telemetry.Relay
}

func (t traceRelay) Export(ctx context.Context, req *coltracepb.ExportTraceServiceRequest) (*coltracepb.ExportTraceServiceResponse, error) {
	if err := t.relay(ctx, req.GetResourceSpans()); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &coltracepb.ExportTraceServiceResponse{}, nil
}
