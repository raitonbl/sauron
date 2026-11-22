package plugin

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/hashicorp/go-hclog"
	goplugin "github.com/hashicorp/go-plugin"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"

	"github.com/delfimarime/hecate/cli/internal/app/telemetry"
	"github.com/delfimarime/hecate/plugin-sdk/extension"
	"github.com/delfimarime/hecate/plugin-sdk/protocol"
)

// GrpcBasedExtensionFactory is the factory of an extension plugin binary.
// New starts the binary, shakes hands, and configures it over gRPC before handing the
// Extension back, as Terraform configures a provider.
type GrpcBasedExtensionFactory struct {
	path   string
	logger hclog.Logger
	relay  telemetry.Relay
	tp     trace.TracerProvider
}

// NewGrpcBasedExtensionFactory returns the Factory of the plugin binary at path.
// logger receives go-plugin's events and the plugin's own logs; relay, nil when Hecate
// records no traces, receives the plugin's spans; tp records a span per call to it.
func NewGrpcBasedExtensionFactory(path string, logger hclog.Logger, relay telemetry.Relay, tp trace.TracerProvider) *GrpcBasedExtensionFactory {
	return &GrpcBasedExtensionFactory{path: path, logger: logger, relay: relay, tp: tp}
}

// New starts a plugin process and sends it cfg. The process inherits none of Hecate's
// environment, so the repository token and the collector's credentials never reach it.
// Settings the plugin rejects are returned as the errors its Factory returned
// (extension.SettingError for one setting), and the process is stopped. Closing the
// Extension stops the process.
func (f *GrpcBasedExtensionFactory) New(ctx context.Context, cfg extension.Configuration) (Extension, error) {
	client := goplugin.NewClient(&goplugin.ClientConfig{
		HandshakeConfig:  protocol.Handshake,
		Cmd:              exec.Command(f.path),
		AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC},
		SkipHostEnv:      true,
		AutoMTLS:         true,
		Logger:           f.logger,
		GRPCDialOptions:  []grpc.DialOption{grpc.WithStatsHandler(telemetry.GRPCClientHandler(f.tp))},
		Plugins:          goplugin.PluginSet{string(protocol.KindExtension): extensionPlugin{relay: f.relay}},
	})
	ext, err := f.start(ctx, client, cfg)
	if err != nil {
		client.Kill()
		return nil, err
	}
	return ext, nil
}

func (f *GrpcBasedExtensionFactory) start(ctx context.Context, client *goplugin.Client, cfg extension.Configuration) (Extension, error) {
	rpc, err := client.Client()
	if err != nil {
		return nil, fmt.Errorf("plugin: start %s: %w", f.path, err)
	}
	raw, err := rpc.Dispense(string(protocol.KindExtension))
	if err != nil {
		return nil, fmt.Errorf("plugin: dispense %s: %w", f.path, err)
	}
	ext, ok := raw.(*extensionClient)
	if !ok {
		return nil, fmt.Errorf("plugin: %s dispensed %T", f.path, raw)
	}
	ext.kill = client.Kill
	if err := ext.configure(ctx, cfg); err != nil {
		_ = rpc.Close() // assure it's killed since it couldnt configure it
		return nil, fmt.Errorf("plugin: %s: %w", f.path, err)
	}
	return ext, nil
}
