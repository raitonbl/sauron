package extension

import (
	"context"
	"fmt"
	"sync"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/delfimarime/hecate/cli/pkg/extension/extensionpb"
)

// grpcServer serves a plugin author's Factory: Configure builds the Extension once,
// and Capabilities and Execute call it.
type grpcServer struct {
	extensionpb.UnimplementedExtensionServiceServer
	factory Factory
	ext     Extension
	mu      sync.Mutex
}

func (s *grpcServer) Configure(ctx context.Context, req *extensionpb.ConfigureRequest) (*extensionpb.ConfigureResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ext != nil {
		return nil, status.Error(codes.FailedPrecondition, "extension: already configured")
	}
	ext, err := s.factory.New(ctx, Configuration{Settings: req.GetSettings().AsMap()})
	if err != nil {
		return &extensionpb.ConfigureResponse{Diagnostics: toDiagnostics(err)}, nil
	}
	s.ext = ext
	return &extensionpb.ConfigureResponse{}, nil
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
		out = append(out, &extensionpb.Expression{Pattern: e.Pattern, Operation: e.Operation})
	}
	return &extensionpb.CapabilitiesResponse{Expressions: out}, nil
}

func (s *grpcServer) Execute(ctx context.Context, req *extensionpb.ExecuteRequest) (*extensionpb.ExecuteResponse, error) {
	ext, err := s.configured()
	if err != nil {
		return nil, err
	}
	resp, err := ext.Execute(ctx, Request{Input: DecodeInput(req.GetInput()), Method: req.GetMethod()})
	if err != nil {
		return nil, status.Error(codes.Unknown, err.Error())
	}
	input, err := EncodeInput(resp.Input)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := &extensionpb.ExecuteResponse{Input: input}
	if resp.Error != nil {
		out.Error = resp.Error.Error()
	}
	return out, nil
}

// close closes the Extension, if Configure built one.
func (s *grpcServer) close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ext == nil {
		return nil
	}
	if err := s.ext.Close(); err != nil {
		return fmt.Errorf("extension: close: %w", err)
	}
	return nil
}

func (s *grpcServer) configured() (Extension, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ext == nil {
		return nil, status.Error(codes.FailedPrecondition, "extension: not configured")
	}
	return s.ext, nil
}
