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

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/protocol"
	"github.com/delfimarime/sauron/plugin-sdk/protocol/extensionpb"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// extensionPlugin is Sauron's go-plugin glue: it dispenses the ExtensionService client.
// The plugin side serves with extension.Serve.
type extensionPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	relay telemetry.Relay
}

// GRPCServer is the plugin's side; Sauron only dispenses.
func (extensionPlugin) GRPCServer(*goplugin.GRPCBroker, *grpc.Server) error {
	return errors.New("plugin: Sauron dispenses; the plugin serves")
}

// GRPCClient returns the extension client, not configured yet.
func (p extensionPlugin) GRPCClient(_ context.Context, broker *goplugin.GRPCBroker, conn *grpc.ClientConn) (any, error) {
	return &extensionClient{rpc: extensionpb.NewExtensionServiceClient(conn), conn: conn, broker: broker, relay: p.relay}, nil
}

// Extension is a launched plugin as Sauron holds it. Capabilities needs no Configure;
// Execute fails until Configure succeeds. Close stops the process, configured or not.
type Extension interface {
	io.Closer
	Capabilities(ctx context.Context) ([]extension.Capability, error)
	// Configure sends the settings, and the broker ID of Sauron's trace relay; the
	// settings the plugin rejects come back as the errors its Factory returned.
	Configure(ctx context.Context, cfg extension.Configuration) error
	// Execute invokes the operation at req.Method, the full gRPC path a Capability
	// names; gRPC routes it to the plugin's method.
	Execute(ctx context.Context, req extension.Request) (extension.Response, error)
}

// extensionClient is the Extension Sauron holds: every call goes to the plugin process,
// and Close stops it.
type extensionClient struct {
	rpc    extensionpb.ExtensionServiceClient
	conn   grpc.ClientConnInterface
	kill   func()
	broker acceptor
	relay  telemetry.Relay
}

// acceptor is the part of go-plugin's broker the client uses.
type acceptor interface {
	NextId() uint32
	AcceptAndServe(id uint32, newServer func([]grpc.ServerOption) *grpc.Server)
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
	return fromDiagnostics(resp.GetDiagnostics())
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

func (c *extensionClient) Capabilities(ctx context.Context) ([]extension.Capability, error) {
	resp, err := c.rpc.Capabilities(ctx, &extensionpb.CapabilitiesRequest{})
	if err != nil {
		return nil, fmt.Errorf("plugin: capabilities: %w", err)
	}
	out := make([]extension.Capability, 0, len(resp.GetExpressions()))
	for _, e := range resp.GetExpressions() {
		expr, err := expression.Parse(e.GetPattern())
		if err != nil {
			return nil, fmt.Errorf("plugin: capabilities: sentence %q: %w", e.GetPattern(), err)
		}
		out = append(out, extension.Capability{
			Expression: expr, Operation: e.GetOperation(), Description: e.GetDescription(), Example: e.GetExample(),
		})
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

// Close stops the plugin process.
func (c *extensionClient) Close() error {
	if c.kill != nil {
		c.kill()
	}
	return nil
}

// fromDiagnostics turns diagnostics back into the errors the plugin's Factory
// returned, a SettingError for each keyed one; nil when there are none.
func fromDiagnostics(diagnostics []*extensionpb.Diagnostic) error {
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
