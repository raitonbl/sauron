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

type launcher func(name, path string) (pluginExtension, error)

// logger receives go-plugin's events and the plugin's own logs; relay, nil when Sauron
// records no traces, receives the plugin's spans once it is configured; tp records a
// span per call to it. The process gets none of Sauron's environment, so the repository
// token and the collector's credentials never reach it.
func newLauncher(logger hclog.Logger, relay telemetry.Relay, tp trace.TracerProvider) launcher {
	return func(name, path string) (pluginExtension, error) {
		client := goplugin.NewClient(&goplugin.ClientConfig{
			HandshakeConfig:  protocol.Handshake,
			Cmd:              exec.Command(path),
			AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC},
			SkipHostEnv:      true,
			AutoMTLS:         true,
			Logger:           logger.Named(name),
			GRPCDialOptions:  []grpc.DialOption{grpc.WithStatsHandler(telemetry.GRPCClientHandler(tp))},
			Plugins:          goplugin.PluginSet{string(protocol.KindExtension): extensionPlugin{relay: relay}},
		})
		ext, err := dispense(path, client)
		if err != nil {
			client.Kill()
			return nil, err
		}
		return ext, nil
	}
}

func dispense(path string, client *goplugin.Client) (pluginExtension, error) {
	rpc, err := client.Client()
	if err != nil {
		return nil, fmt.Errorf("plugin: start %s: %w", path, err)
	}
	raw, err := rpc.Dispense(string(protocol.KindExtension))
	if err != nil {
		return nil, fmt.Errorf("plugin: dispense %s: %w", path, err)
	}
	ext, ok := raw.(*extensionClient)
	if !ok {
		return nil, fmt.Errorf("plugin: %s dispensed %T", path, raw)
	}
	ext.kill = client.Kill
	return ext, nil
}
