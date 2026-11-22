package extension

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/delfimarime/hecate/plugin-sdk/extension/extensionpb"
	"github.com/delfimarime/hecate/plugin-sdk/tracing"
)

// grpcServer serves a plugin author's Factory: Configure builds the Extension once,
// Capabilities asks it, and each operation's RPC calls its method.
type grpcServer struct {
	extensionpb.UnimplementedExtensionServiceServer
	factory  Factory
	services []service
	ext      Extension
	mu       sync.Mutex
	// broker reaches Hecate's trace relay; name is the plugin's service.name.
	broker      dialer
	name        string
	stopTracing tracing.Shutdown
}

// dialer is the part of go-plugin's broker the server uses.
type dialer interface {
	Dial(id uint32) (*grpc.ClientConn, error)
}

func (s *grpcServer) Configure(ctx context.Context, req *extensionpb.ConfigureRequest) (*extensionpb.ConfigureResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ext != nil {
		return nil, status.Error(codes.FailedPrecondition, "extension: already configured")
	}
	if err := s.relayTraces(ctx, req.GetTraceBrokerId()); err != nil {
		return nil, status.Error(codes.Unavailable, err.Error())
	}
	ext, err := s.factory.New(ctx, Configuration{Settings: req.GetSettings().AsMap()})
	if err != nil {
		return &extensionpb.ConfigureResponse{Diagnostics: toDiagnostics(err)}, nil
	}
	if err := s.check(ext); err != nil {
		return &extensionpb.ConfigureResponse{Diagnostics: toDiagnostics(errors.Join(err, ext.Close()))}, nil
	}
	s.ext = ext
	return &extensionpb.ConfigureResponse{}, nil
}

// relayTraces exports the plugin's spans to Hecate's relay at broker id; 0 means Hecate
// records no traces. Only the spans that start after Configure are recorded.
func (s *grpcServer) relayTraces(ctx context.Context, id uint32) error {
	if id == 0 || s.stopTracing != nil {
		return nil
	}
	if s.broker == nil {
		return errors.New("extension: trace relay: no broker")
	}
	conn, err := s.broker.Dial(id)
	if err != nil {
		return fmt.Errorf("extension: trace relay: %w", err)
	}
	stop, err := tracing.Relayed(ctx, conn, s.name)
	if err != nil {
		return errors.Join(err, conn.Close())
	}
	s.stopTracing = stop
	return nil
}

// check tells whether ext has the operations of every service.
func (s *grpcServer) check(ext Extension) error {
	for _, svc := range s.services {
		if err := svc.check(ext); err != nil {
			return err
		}
	}
	return nil
}

func (s *grpcServer) Capabilities(ctx context.Context, _ *extensionpb.CapabilitiesRequest) (*extensionpb.CapabilitiesResponse, error) {
	ext, err := s.configured()
	if err != nil {
		return nil, err
	}
	expressions, err := ext.Capabilities(ctx)
	if err != nil {
		return nil, status.Error(codes.Unknown, err.Error())
	}
	out := make([]*extensionpb.Expression, 0, len(expressions))
	for _, e := range expressions {
		for _, svc := range s.services {
			if err := svc.accepts(e.Operation, e.Pattern); err != nil {
				return nil, status.Error(codes.FailedPrecondition, err.Error())
			}
		}
		out = append(out, &extensionpb.Expression{Pattern: e.Pattern, Operation: e.Operation})
	}
	return &extensionpb.CapabilitiesResponse{Expressions: out}, nil
}

// handler is the gRPC handler of the operation name, served at path.
func (s *grpcServer) handler(path, name string) grpc.MethodHandler {
	return func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
		in := &extensionpb.OperationRequest{}
		if err := dec(in); err != nil {
			return nil, err
		}
		call := func(ctx context.Context, req any) (any, error) {
			in, _ := req.(*extensionpb.OperationRequest)
			return s.operate(ctx, path, name, in)
		}
		if interceptor == nil {
			return call(ctx, in)
		}
		return interceptor(ctx, in, &grpc.UnaryServerInfo{Server: srv, FullMethod: path}, call)
	}
}

// operate calls the operation name of the configured Extension with in, sent to path.
func (s *grpcServer) operate(ctx context.Context, path, name string, in *extensionpb.OperationRequest) (*extensionpb.OperationResponse, error) {
	ext, err := s.configured()
	if err != nil {
		return nil, err
	}
	req := DecodeRequest(path, in)
	resp, err := operation(ctx, ext, name, req)
	if err != nil {
		return nil, status.Error(codes.Unknown, err.Error())
	}
	resp.Changes = append(req.Values.Changes(), resp.Changes...)
	out, err := EncodeResponse(resp)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return out, nil
}

// close closes the Extension, if Configure built one, and stops relaying traces.
func (s *grpcServer) close(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	if s.ext != nil {
		if err := s.ext.Close(); err != nil {
			errs = append(errs, fmt.Errorf("extension: close: %w", err))
		}
	}
	if s.stopTracing != nil {
		errs = append(errs, s.stopTracing(ctx))
	}
	return errors.Join(errs...)
}

func (s *grpcServer) configured() (Extension, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ext == nil {
		return nil, status.Error(codes.FailedPrecondition, "extension: not configured")
	}
	return s.ext, nil
}
