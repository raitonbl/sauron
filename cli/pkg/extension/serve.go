package extension

import (
	"context"
	"errors"

	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"

	"github.com/delfimarime/hecate/cli/pkg/extension/extensionpb"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// GRPCPlugin is the plugin side's go-plugin glue: it serves Factory as the
// ExtensionService. Hecate dispenses the client with glue of its own.
type GRPCPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	Factory Factory
	server  *grpcServer
}

// GRPCServer registers the ExtensionService of Factory.
func (p *GRPCPlugin) GRPCServer(_ *goplugin.GRPCBroker, s *grpc.Server) error {
	p.server = &grpcServer{factory: p.Factory}
	extensionpb.RegisterExtensionServiceServer(s, p.server)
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

// Serve runs an extension plugin: the main of a plugin binary calls it with its
// Factory. It returns when Hecate stops the plugin, once the Extension is closed.
func Serve(factory Factory) error {
	p := &GRPCPlugin{Factory: factory}
	goplugin.Serve(&goplugin.ServeConfig{
		HandshakeConfig: plugin.Handshake,
		Plugins:         goplugin.PluginSet{string(plugin.KindExtension): p},
		GRPCServer:      goplugin.DefaultGRPCServer,
	})
	return p.close()
}
