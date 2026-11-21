package extension

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	goplugin "github.com/hashicorp/go-plugin"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"

	"github.com/delfimarime/hecate/cli/pkg/extension/extensionpb"
	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// GRPCPlugin is the plugin side's go-plugin glue: it serves the ExtensionService of a
// Factory and the services of its operations. Hecate dispenses the client with glue of
// its own.
type GRPCPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	factory  Factory
	services []service
	server   *grpcServer
}

// NewGRPCPlugin returns the glue that serves factory and the services opts declare;
// at least one WithService is needed for the extension to have operations.
func NewGRPCPlugin(factory Factory, opts ...Option) (*GRPCPlugin, error) {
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
	return &GRPCPlugin{factory: factory, services: o.services}, nil
}

// GRPCServer registers the ExtensionService and the services of the operations.
func (p *GRPCPlugin) GRPCServer(_ *goplugin.GRPCBroker, s *grpc.Server) error {
	p.server = &grpcServer{factory: p.factory, services: p.services}
	extensionpb.RegisterExtensionServiceServer(s, p.server)
	for _, svc := range p.services {
		s.RegisterService(svc.desc(p.server), p.server)
	}
	return nil
}

// GRPCClient is Hecate's side; a plugin only serves.
func (*GRPCPlugin) GRPCClient(context.Context, *goplugin.GRPCBroker, *grpc.ClientConn) (any, error) {
	return nil, errors.New("extension: a plugin serves; Hecate dispenses the client")
}

// close closes the Extension the server built, if any.
func (p *GRPCPlugin) close() error {
	if p.server == nil {
		return nil
	}
	return p.server.close()
}

// Serve runs an extension plugin: the main of a plugin binary calls it with its Factory
// and a WithService per service of operations. It returns at once when opts are wrong,
// and otherwise when Hecate stops the plugin, once the Extension is closed and its spans
// flushed.
//
// Hecate hands the plugin its OTEL_* variables, and every call carries the trace
// context: the plugin's spans, and those of the HTTP clients it builds with
// tracing.HTTPClient, join Hecate's trace. ctx bounds the tracing setup and shutdown;
// the plugin's spans carry its binary's name as service.name.
func Serve(ctx context.Context, factory Factory, opts ...Option) error {
	p, err := NewGRPCPlugin(factory, opts...)
	if err != nil {
		return err
	}
	shutdown, err := tracing.Setup(ctx, filepath.Base(os.Args[0]), "")
	if err != nil {
		return err //nolint:wrapcheck // tracing's own
	}
	goplugin.Serve(&goplugin.ServeConfig{
		HandshakeConfig: plugin.Handshake,
		Plugins:         goplugin.PluginSet{string(plugin.KindExtension): p},
		GRPCServer:      newGRPCServer,
	})
	return errors.Join(p.close(), shutdown(ctx))
}

// newGRPCServer is go-plugin's server with a span per call, continuing the trace the
// call carries.
func newGRPCServer(opts []grpc.ServerOption) *grpc.Server {
	return grpc.NewServer(append(opts, grpc.StatsHandler(otelgrpc.NewServerHandler()))...)
}
