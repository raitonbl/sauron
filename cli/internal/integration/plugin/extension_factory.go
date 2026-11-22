package plugin

import (
	"fmt"
	"os/exec"

	"github.com/hashicorp/go-hclog"
	goplugin "github.com/hashicorp/go-plugin"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/plugin-sdk/protocol"
)

// GrpcBasedExtensionFactory is the factory of an extension plugin binary: Launch starts
// it and shakes hands, and the Extension it returns is configured separately, as
// Terraform reads a provider's schema before it configures it.
type GrpcBasedExtensionFactory struct {
	path   string
	logger hclog.Logger
	relay  telemetry.Relay
	tp     trace.TracerProvider
}

// NewGrpcBasedExtensionFactory returns the Factory of the plugin binary at path.
// logger receives go-plugin's events and the plugin's own logs; relay, nil when Sauron
// records no traces, receives the plugin's spans once it is configured; tp records a
// span per call to it.
func NewGrpcBasedExtensionFactory(path string, logger hclog.Logger, relay telemetry.Relay, tp trace.TracerProvider) *GrpcBasedExtensionFactory {
	return &GrpcBasedExtensionFactory{path: path, logger: logger, relay: relay, tp: tp}
}

// Launch starts a plugin process, with none of Sauron's environment, so the repository
// token and the collector's credentials never reach it. Closing the Extension stops
// the process.
func (f *GrpcBasedExtensionFactory) Launch() (Extension, error) {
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
	ext, err := f.dispense(client)
	if err != nil {
		client.Kill()
		return nil, err
	}
	return ext, nil
}

func (f *GrpcBasedExtensionFactory) dispense(client *goplugin.Client) (Extension, error) {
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
	return ext, nil
}
