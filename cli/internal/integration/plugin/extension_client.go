package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"

	goplugin "github.com/hashicorp/go-plugin"
	coltracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/protocol"
	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"
)

type extensionPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	relay telemetry.Relay
}

// The plugin side serves with extension.Serve; Sauron only dispenses.
func (extensionPlugin) GRPCServer(*goplugin.GRPCBroker, *grpc.Server) error {
	return errors.New("plugin: Sauron dispenses; the plugin serves")
}

func (p extensionPlugin) GRPCClient(_ context.Context, broker *goplugin.GRPCBroker, conn *grpc.ClientConn) (any, error) {
	return &extensionClient{rpc: extensionpb.NewExtensionServiceClient(conn), conn: conn, broker: broker, relay: p.relay}, nil
}

// Capabilities needs no Configure; Execute fails until Configure succeeds. Close stops
// the process, configured or not.
type pluginExtension interface {
	io.Closer
	Capabilities(ctx context.Context) (pluginCapabilities, error)
	// Configure sends the settings, and the broker ID of Sauron's trace relay; the
	// settings the plugin rejects come back as the errors its Factory returned.
	Configure(ctx context.Context, cfg extension.Configuration) error
	// req.Method is the full gRPC path a Capability names.
	Execute(ctx context.Context, req extension.Request) (extension.Response, error)
}

type pluginCapabilities struct {
	sentences []extension.Capability
	schema    extension.Schema
	metadata  extension.Metadata
}

type extensionClient struct {
	rpc    extensionpb.ExtensionServiceClient
	conn   grpc.ClientConnInterface
	kill   func()
	broker *goplugin.GRPCBroker
	relay  telemetry.Relay
}

func (c *extensionClient) Configure(ctx context.Context, cfg extension.Configuration) error {
	settings, err := structpb.NewStruct(cfg.Settings)
	if err != nil {
		return fmt.Errorf("plugin: encode settings: %w", err)
	}
	resp, err := c.rpc.Configure(ctx, &extensionpb.ConfigureRequest{Settings: settings, TraceBrokerId: c.serveTraceRelay()})
	if err != nil {
		return fmt.Errorf("plugin: configure: %w", err)
	}
	return c.fromDiagnostics(resp.GetDiagnostics())
}

// serveTraceRelay serves the OTLP TraceService on a new broker ID, for the plugin to
// export its spans to, and returns the ID; 0 when Sauron records no traces. It serves
// until the plugin stops.
func (c *extensionClient) serveTraceRelay() uint32 {
	if c.relay == nil || c.broker == nil {
		return 0
	}
	id := c.broker.NextId()
	go c.broker.AcceptAndServe(id, func(opts []grpc.ServerOption) *grpc.Server {
		s := grpc.NewServer(opts...)
		coltracepb.RegisterTraceServiceServer(s, traceRelay{relay: c.relay})
		return s
	})
	return id
}

func (c *extensionClient) Capabilities(ctx context.Context) (pluginCapabilities, error) {
	resp, err := c.rpc.Capabilities(ctx, &extensionpb.CapabilitiesRequest{})
	if err != nil {
		return pluginCapabilities{}, fmt.Errorf("plugin: capabilities: %w", err)
	}
	schema, err := protocol.DecodeSchema(resp.GetSchema())
	if err != nil {
		return pluginCapabilities{}, fmt.Errorf("plugin: capabilities: %w", err)
	}
	sentences := make([]extension.Capability, 0, len(resp.GetExpressions()))
	for _, e := range resp.GetExpressions() {
		expr, err := expression.Parse(e.GetPattern())
		if err != nil {
			return pluginCapabilities{}, fmt.Errorf("plugin: capabilities: sentence %q: %w", e.GetPattern(), err)
		}
		sentences = append(sentences, extension.Capability{
			Expression: expr, Operation: e.GetOperation(), Description: e.GetDescription(), Example: e.GetExample(),
		})
	}
	metadata, err := c.decodeMetadata(resp.GetMetadata())
	if err != nil {
		return pluginCapabilities{}, err
	}
	return pluginCapabilities{sentences: sentences, schema: schema, metadata: metadata}, nil
}

// A plugin built with another SDK, or a stale one, may answer no name or version;
// Serve refuses to serve one, and so does the host.
func (c *extensionClient) decodeMetadata(m *extensionpb.Metadata) (extension.Metadata, error) {
	out := extension.Metadata{Name: m.GetName(), Description: m.GetDescription(), Version: m.GetVersion()}
	if out.Name == "" {
		return extension.Metadata{}, errors.New("plugin: capabilities: metadata: name is required")
	}
	if out.Version == "" {
		return extension.Metadata{}, errors.New("plugin: capabilities: metadata: version is required")
	}
	return out, nil
}

func (c *extensionClient) Execute(ctx context.Context, req extension.Request) (extension.Response, error) {
	in, err := protocol.EncodeRequest(req)
	if err != nil {
		return extension.Response{}, err
	}
	out := &extensionpb.OperationResponse{}
	if err := c.conn.Invoke(ctx, req.Method, in, out); err != nil {
		return extension.Response{}, fmt.Errorf("plugin: %s: %w", req.Method, err)
	}
	resp, err := protocol.DecodeResponse(out)
	if err != nil {
		return extension.Response{}, fmt.Errorf("plugin: %s: %w", req.Method, err)
	}
	return resp, nil
}

func (c *extensionClient) Close() error {
	if c.kill != nil {
		c.kill()
	}
	return nil
}

func (c *extensionClient) fromDiagnostics(diagnostics []*extensionpb.Diagnostic) error {
	errs := make([]error, 0, len(diagnostics))
	for _, d := range diagnostics {
		if d.GetKey() == "" {
			errs = append(errs, errors.New(d.GetMessage()))
			continue
		}
		errs = append(errs, &extension.SettingError{Key: d.GetKey(), Err: errors.New(d.GetMessage())})
	}
	return errors.Join(errs...)
}
