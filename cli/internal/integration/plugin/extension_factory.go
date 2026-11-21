package plugin

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/hashicorp/go-hclog"
	goplugin "github.com/hashicorp/go-plugin"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"

	"github.com/delfimarime/hecate/cli/pkg/extension"
	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
	pluginapi "github.com/delfimarime/hecate/cli/pkg/plugin"
)

// GrpcBasedExtensionFactory is the factory of an extension plugin binary.
// New starts the binary, shakes hands, and configures it over gRPC before handing the
// Extension back, as Terraform configures a provider.
type GrpcBasedExtensionFactory struct {
	path   string
	logger hclog.Logger
}

// NewGrpcBasedExtensionFactory returns the Factory of the plugin binary at path.
// logger receives go-plugin's events and the plugin's own logs.
func NewGrpcBasedExtensionFactory(path string, logger hclog.Logger) *GrpcBasedExtensionFactory {
	return &GrpcBasedExtensionFactory{path: path, logger: logger}
}

// New starts a plugin process and sends it cfg. The process inherits none of Hecate's
// environment but the OTEL_* variables, so the repository token and the like never
// reach it. Settings the plugin
// rejects are returned as the errors its Factory returned (extension.SettingError for
// one setting), and the process is stopped. Closing the Extension stops the process.
func (f *GrpcBasedExtensionFactory) New(ctx context.Context, cfg extension.Configuration) (Extension, error) {
	client := goplugin.NewClient(&goplugin.ClientConfig{
		HandshakeConfig:  pluginapi.Handshake,
		Plugins:          goplugin.PluginSet{string(pluginapi.KindExtension): extensionPlugin{}},
		Cmd:              f.command(),
		AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC},
		SkipHostEnv:      true,
		AutoMTLS:         true,
		Logger:           f.logger,
		// One span per call, and the trace context to the plugin, whose spans join it.
		GRPCDialOptions: []grpc.DialOption{grpc.WithStatsHandler(otelgrpc.NewClientHandler())},
	})
	ext, err := f.start(ctx, client, cfg)
	if err != nil {
		client.Kill()
		return nil, err
	}
	return ext, nil
}

// command starts the binary with only the OTEL_* variables of Hecate's environment, so
// the plugin exports its spans where Hecate does; go-plugin adds its own variables.
func (f *GrpcBasedExtensionFactory) command() *exec.Cmd {
	cmd := exec.Command(f.path)
	cmd.Env = tracing.Environ()
	return cmd
}

func (f *GrpcBasedExtensionFactory) start(ctx context.Context, client *goplugin.Client, cfg extension.Configuration) (Extension, error) {
	rpc, err := client.Client()
	if err != nil {
		return nil, fmt.Errorf("plugin: start %s: %w", f.path, err)
	}
	raw, err := rpc.Dispense(string(pluginapi.KindExtension))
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
