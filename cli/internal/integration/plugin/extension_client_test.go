package plugin

import (
	"context"
	"errors"
	"testing"
	"time"

	goplugin "github.com/hashicorp/go-plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/protocol"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

const (
	registryService = "acme.registry.v1.RegistryService"
	imagePath       = "/" + registryService + "/ImageShouldExist"
)

// registry is an extension with one operation, as a plugin author writes it. The
// operation's response may be a function of the request.
type registry struct {
	mock.Mock
}

func (r *registry) Close() error {
	return r.Called().Error(0)
}

func (r *registry) ImageShouldExist(ctx context.Context, req extension.Request) (extension.Response, error) {
	args := r.Called(ctx, req)
	if f, ok := args.Get(0).(func(extension.Request) extension.Response); ok {
		return f(req), args.Error(1)
	}
	resp, _ := args.Get(0).(extension.Response)
	return resp, args.Error(1)
}

// bothSides is the plugin's server glue and Sauron's client glue in one, for go-plugin's
// in-process connection, which serves and dispenses from the same plugin.
type bothSides struct {
	goplugin.NetRPCUnsupportedPlugin

	server goplugin.GRPCPlugin
	client extensionPlugin
}

func (b *bothSides) GRPCServer(broker *goplugin.GRPCBroker, s *grpc.Server) error {
	return b.server.GRPCServer(broker, s) //nolint:wrapcheck // the glue's own
}

func (b *bothSides) GRPCClient(ctx context.Context, broker *goplugin.GRPCBroker, conn *grpc.ClientConn) (any, error) {
	return b.client.GRPCClient(ctx, broker, conn)
}

// connect serves factory in process with the registry service, as a plugin binary
// would, and returns the client Sauron would dispense.
func connect(t *testing.T, factory extension.Factory) *extensionClient {
	t.Helper()
	return connectRelaying(t, factory, nil)
}

// connectRelaying is connect with Sauron relaying the plugin's spans to relay.
func connectRelaying(t *testing.T, factory extension.Factory, relay telemetry.Relay) *extensionClient {
	t.Helper()
	return serve(t, factory, relay, extension.WithService(registryService, (*registry)(nil)))
}

// serve serves factory in process with the services opts name, as a plugin binary
// would, and returns the client Sauron would dispense, relaying the spans to relay.
func serve(t *testing.T, factory extension.Factory, relay telemetry.Relay, opts ...extension.Option) *extensionClient {
	t.Helper()
	server, err := extension.NewGRPCPlugin(factory, opts...)
	require.NoError(t, err)
	client, _ := goplugin.TestPluginGRPCConn(t, false, map[string]goplugin.Plugin{
		string(protocol.KindExtension): &bothSides{server: server, client: extensionPlugin{relay: relay}},
	})
	// Close asks the server to shut down (go-plugin's Shutdown RPC), which stops it.
	t.Cleanup(func() { _ = client.Close() })
	raw, err := client.Dispense(string(protocol.KindExtension))
	require.NoError(t, err)
	c, ok := raw.(*extensionClient)
	require.True(t, ok)
	return c
}

// factoryOf is a plugin's Factory with capabilities, which New, if called, builds ext
// with.
func factoryOf(ext extension.Extension, capabilities ...extension.Capability) *MockBasedFactory {
	factory := &MockBasedFactory{}
	factory.On("Capabilities").Return(capabilities)
	factory.On("New", mock.Anything, mock.Anything).Return(ext, nil).Maybe()
	return factory
}

func TestExtensionClientConfigure(t *testing.T) {
	tests := []struct {
		name    string
		cfg     extension.Configuration
		setup   func(*MockBasedFactory)
		wantKey []string
		wantErr bool
	}{
		{
			name: "accepted settings",
			cfg:  extension.Configuration{Settings: map[string]any{"url": "https://nexus.local", "retries": 3}},
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, extension.Configuration{Settings: map[string]any{"url": "https://nexus.local", "retries": float64(3)}}).Return(&registry{}, nil)
			},
		},
		{
			name: "the settings the plugin rejects",
			cfg:  extension.Configuration{Settings: map[string]any{}},
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, mock.Anything).Return(nil, errors.Join(&extension.SettingError{Key: "url", Err: errors.New("required")}, &extension.SettingError{Key: "auth.token", Err: errors.New("required")}))
			},
			wantKey: []string{"url", "auth.token"},
			wantErr: true,
		},
		{
			name:    "settings that cannot be encoded",
			cfg:     extension.Configuration{Settings: map[string]any{"ch": make(chan int)}},
			setup:   func(*MockBasedFactory) {},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := &MockBasedFactory{}
			factory.On("Capabilities").Return(nil)
			tt.setup(factory)
			c := connect(t, factory)

			// Act
			err := c.Configure(t.Context(), tt.cfg)

			// Assert
			if !tt.wantErr {
				require.NoError(t, err)
				factory.AssertExpectations(t)
				return
			}
			require.Error(t, err)
			assert.Equal(t, tt.wantKey, settingKeys(err))
		})
	}
}

func TestExtensionClientConfigureRelaysTraces(t *testing.T) {
	// Arrange
	previous := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	ext := &registry{}
	ext.On("ImageShouldExist", mock.Anything, mock.Anything).Return(func(extension.Request) extension.Response {
		_, span := otel.Tracer("acme").Start(context.Background(), "lookup") // as a plugin author would
		span.End()
		return extension.Response{}
	}, nil)
	relayed := &relayedSpans{}
	c := connectRelaying(t, factoryOf(ext), relayed.relay)

	// Act
	require.NoError(t, c.Configure(t.Context(), extension.Configuration{}))
	_, err := c.Execute(t.Context(), extension.Request{Method: imagePath})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"lookup"}, relayed.names(), "the plugin's span reached Sauron's relay as it ended")
}

// settingKeys returns the keys of the SettingErrors joined in err.
func settingKeys(err error) []string {
	joined, ok := err.(interface{ Unwrap() []error }) //nolint:errorlint // errors.Join's own shape
	if !ok {
		return nil
	}
	var keys []string
	for _, e := range joined.Unwrap() {
		if setting, ok := errors.AsType[*extension.SettingError](e); ok {
			keys = append(keys, setting.Key)
		}
	}
	return keys
}

func TestExtensionClientCapabilities(t *testing.T) {
	tests := []struct {
		name         string
		capabilities []extension.Capability
		want         []extension.Capability
		wantErr      string
	}{
		{
			name: "the plugin's capabilities, before Configure",
			capabilities: []extension.Capability{{
				Expression:  expression.MustParse(`the image "{string}" should exist`),
				Operation:   imagePath,
				Description: "The image exists.",
				Example:     `the image "alpine" should exist`,
			}},
			want: []extension.Capability{{
				Expression:  expression.MustParse(`the image "{string}" should exist`),
				Operation:   imagePath,
				Description: "The image exists.",
				Example:     `the image "alpine" should exist`,
			}},
		},
		{name: "none", want: []extension.Capability{}},
		{
			name:         "a sentence Sauron cannot read",
			capabilities: []extension.Capability{{Expression: expression.Expression{Text: `job {Name}`}, Operation: "/acme.v1.Other/Job"}},
			wantErr:      `plugin: capabilities: sentence "job {Name}": expression: invalid declaration`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := factoryOf(&registry{}, tt.capabilities...)
			c := connect(t, factory)

			// Act
			got, err := c.Capabilities(t.Context())

			// Assert
			factory.AssertNotCalled(t, "New", mock.Anything, mock.Anything)
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExtensionClientExecute(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	ref := &step.GitRef{Branch: "release/1", SHA: "abc", MergeRequest: step.MergeRequest{ID: 7}, Event: step.EventPush, At: at}
	workflow := &step.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name         string
		req          extension.Request
		setup        func(*registry)
		unconfigured bool
		want         extension.Response
		wantCode     codes.Code
		wantErr      bool
	}{
		{
			name: "the operation at the path receives the request; its changes come back",
			req:  extension.Request{Method: imagePath, Arguments: []any{"x:1.0", "nexus"}, Input: extension.Input{Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: ref, Workflow: workflow, Files: extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"})}},
			setup: func(e *registry) {
				e.On("ImageShouldExist", mock.Anything, extension.Request{Method: imagePath, Arguments: []any{"x:1.0", "nexus"}, Input: extension.Input{Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: ref, Workflow: workflow, Files: extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"})}}).
					Run(func(args mock.Arguments) {
						req := args.Get(1).(extension.Request) //nolint:forcetypeassert // the operation's request
						_ = req.Values.Set("digest", "sha256:1")
					}).
					Return(extension.Response{}, nil)
			},
			want: extension.Response{Changes: []extension.Change{{Key: "digest", Value: "sha256:1", Action: extension.ActionSet}}},
		},
		{
			name: "a check that fails",
			req:  extension.Request{Method: imagePath},
			setup: func(e *registry) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).Return(extension.Response{Error: errors.New("no such image")}, nil)
			},
			want: extension.Response{Error: errors.New("no such image")},
		},
		{
			name: "the operation errs",
			req:  extension.Request{Method: imagePath},
			setup: func(e *registry) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).Return(extension.Response{}, errBoom)
			},
			wantCode: codes.Unknown,
			wantErr:  true,
		},
		{
			name:     "an operation the plugin does not serve",
			req:      extension.Request{Method: "/" + registryService + "/PackageShouldExist"},
			setup:    func(*registry) {},
			wantCode: codes.Unimplemented,
			wantErr:  true,
		},
		{
			name:         "before Configure",
			req:          extension.Request{Method: imagePath},
			setup:        func(*registry) {},
			unconfigured: true,
			wantCode:     codes.FailedPrecondition,
			wantErr:      true,
		},
		{
			name:    "a request that cannot be encoded",
			req:     extension.Request{Method: imagePath, Arguments: []any{make(chan int)}},
			setup:   func(*registry) {},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &registry{}
			tt.setup(ext)
			c := connect(t, factoryOf(ext))
			if !tt.unconfigured {
				require.NoError(t, c.Configure(t.Context(), extension.Configuration{}))
			}

			// Act
			got, err := c.Execute(t.Context(), tt.req)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				if tt.wantCode != codes.OK {
					assert.Equal(t, tt.wantCode, status.Code(errors.Unwrap(err)))
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			ext.AssertExpectations(t)
		})
	}
}

func TestExtensionClientClose(t *testing.T) {
	tests := []struct {
		name   string
		kill   bool
		killed bool
	}{
		{name: "stops the plugin", kill: true, killed: true},
		{name: "nothing to stop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			killed := false
			c := &extensionClient{}
			if tt.kill {
				c.kill = func() { killed = true }
			}

			// Act
			err := c.Close()

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.killed, killed)
		})
	}
}

func TestExtensionPluginGRPCServer(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "Sauron only dispenses"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := extensionPlugin{}

			// Act
			err := p.GRPCServer(nil, nil)

			// Assert
			require.Error(t, err)
		})
	}
}

var errBoom = errors.New("boom")
