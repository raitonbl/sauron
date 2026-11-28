package extension

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/delfimarime/sauron/plugin-sdk/internal/relay"
	"github.com/delfimarime/sauron/plugin-sdk/internal/wire"
	"github.com/delfimarime/sauron/plugin-sdk/protocol"
	"github.com/delfimarime/sauron/plugin-sdk/protocol/extensionpb"
)

// Serve runs an extension plugin: the main of a plugin binary calls it with its Factory
// and a WithService per service of operations. It returns at once when opts are wrong,
// a capability's operation cannot take its sentence's values or the Factory's Schema
// breaks the rules of Schema and Attribute, or its Metadata has no name or version, and otherwise when Sauron stops the plugin,
// once the Extension is closed.
//
// Every call carries the trace context, and when Sauron records traces, the plugin's
// spans (and those of the HTTP clients it builds with HTTPClient) go to Sauron,
// which records them with its own; the plugin needs no OTEL_* settings. They carry its
// binary's name as service.name. ctx bounds the shutdown.
func Serve(ctx context.Context, factory Factory, opts ...Option) error {
	p, err := newGRPCPlugin(factory, opts...)
	if err != nil {
		return err
	}
	relay.Propagate()
	goplugin.Serve(&goplugin.ServeConfig{
		HandshakeConfig: protocol.Handshake,
		Plugins:         goplugin.PluginSet{string(protocol.KindExtension): p},
		GRPCServer:      newGRPCServer,
	})
	return p.close(ctx)
}

// NewGRPCPlugin returns the go-plugin glue Serve serves, for serving factory in
// process, as Sauron's tests do with go-plugin's in-process connection. A plugin's main
// calls Serve instead.
func NewGRPCPlugin(factory Factory, opts ...Option) (goplugin.GRPCPlugin, error) {
	return newGRPCPlugin(factory, opts...)
}

// grpcPlugin is the plugin side's go-plugin glue: it serves the ExtensionService of a
// Factory and the services of its operations. Sauron dispenses the client with glue of
// its own.
type grpcPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	factory      Factory
	capabilities []Capability
	schema       Schema
	metadata     Metadata
	services     []service
	server       *grpcServer
	name         string
}

// newGRPCPlugin needs at least one WithService for the extension to have operations,
// every capability's operation to take its sentence's values, a valid schema and a
// metadata with a name and a version.
func newGRPCPlugin(factory Factory, opts ...Option) (*grpcPlugin, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if len(o.services) == 0 && len(o.errs) == 0 {
		o.errs = append(o.errs, errors.New("extension: no service; declare one with WithService"))
	}
	if err := errors.Join(o.errs...); err != nil {
		return nil, err
	}
	capabilities, metadata, schema := factory.Capabilities(), factory.Metadata(), factory.Schema()
	if err := errors.Join(accepts(o.services, capabilities), wire.CheckSchema(schema), metadata.check()); err != nil {
		return nil, err
	}
	return &grpcPlugin{
		factory: factory, capabilities: capabilities, schema: schema, metadata: metadata, services: o.services, name: filepath.Base(os.Args[0]),
	}, nil
}

// accepts tells whether the operation of every capability takes its sentence's values.
func accepts(services []service, capabilities []Capability) error {
	var errs []error
	for _, c := range capabilities {
		for _, svc := range services {
			if err := svc.accepts(c.Operation, c.Expression); err != nil {
				errs = append(errs, fmt.Errorf("extension: sentence %q: %w", c.Expression.Text, err))
			}
		}
	}
	return errors.Join(errs...)
}

// GRPCServer registers the ExtensionService and the services of the operations.
func (p *grpcPlugin) GRPCServer(broker *goplugin.GRPCBroker, s *grpc.Server) error {
	p.server = &grpcServer{
		factory: p.factory, capabilities: p.capabilities, schema: p.schema, metadata: p.metadata, services: p.services, broker: broker, name: p.name,
	}
	extensionpb.RegisterExtensionServiceServer(s, p.server)
	for _, svc := range p.services {
		s.RegisterService(svc.desc(p.server), p.server)
	}
	return nil
}

// GRPCClient is Sauron's side; a plugin only serves.
func (*grpcPlugin) GRPCClient(context.Context, *goplugin.GRPCBroker, *grpc.ClientConn) (any, error) {
	return nil, errors.New("extension: a plugin serves; Sauron dispenses the client")
}

// close closes the Extension the server built, if any, and stops relaying traces.
func (p *grpcPlugin) close(ctx context.Context) error {
	if p.server == nil {
		return nil
	}
	return p.server.close(ctx)
}

// newGRPCServer is go-plugin's server with a span per call, continuing the trace the
// call carries.
func newGRPCServer(opts []grpc.ServerOption) *grpc.Server {
	return grpc.NewServer(append(opts, grpc.StatsHandler(relay.ServerHandler()))...)
}

// grpcServer serves a plugin author's Factory: Capabilities answers from the start,
// Configure builds the Extension once, and each operation's RPC calls its method.
type grpcServer struct {
	extensionpb.UnimplementedExtensionServiceServer
	factory      Factory
	capabilities []Capability
	schema       Schema
	metadata     Metadata
	services     []service
	ext          Extension
	mu           sync.Mutex
	// broker reaches Sauron's trace relay; name is the plugin's service.name.
	broker      dialer
	name        string
	stopTracing relay.Shutdown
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

// relayTraces exports the plugin's spans to Sauron's relay at broker id; 0 means Sauron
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
	stop, err := relay.Relayed(ctx, conn, s.name)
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

// Capabilities needs no Configure: the sentences, the metadata and the schema are the
// Factory's, the same whatever the settings.
func (s *grpcServer) Capabilities(context.Context, *extensionpb.CapabilitiesRequest) (*extensionpb.CapabilitiesResponse, error) {
	out := make([]*extensionpb.Expression, 0, len(s.capabilities))
	for _, c := range s.capabilities {
		out = append(out, &extensionpb.Expression{
			Pattern: c.Expression.Text, Operation: c.Operation, Description: c.Description, Example: c.Example,
		})
	}
	return &extensionpb.CapabilitiesResponse{Expressions: out, Schema: wire.EncodeSchema(s.schema), Metadata: s.metadata.encode()}, nil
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
	req := wire.DecodeRequest(path, in)
	resp, err := operation(ctx, ext, name, req)
	if err != nil {
		return nil, status.Error(codes.Unknown, err.Error())
	}
	out, err := wire.EncodeResponse(req, resp)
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
