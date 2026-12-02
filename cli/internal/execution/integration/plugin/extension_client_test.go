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

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/protocol"
	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

const (
	registryService = "acme.registry.v1.RegistryService"
	imagePath       = "/" + registryService + "/ImageShouldExist"
)

func connect(t *testing.T, factory extension.Factory) *extensionClient {
	t.Helper()
	return connectRelaying(t, factory, nil)
}

func connectRelaying(t *testing.T, factory extension.Factory, relay telemetry.Relay) *extensionClient {
	t.Helper()
	return serve(t, factory, relay, extension.WithService(registryService, (*MockBasedImageExtension)(nil)))
}

func TestExtensionClientConfigure(t *testing.T) {
	tests := []struct {
		name    string
		cfg     extension.Configuration
		setup   func(*MockBasedFactory)
		wantKey []string
		wantMsg string
	}{
		{
			name: "accepted settings",
			cfg:  extension.Configuration{Settings: map[string]any{"url": "https://nexus.local", "retries": 3}},
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, extension.Configuration{Settings: map[string]any{"url": "https://nexus.local", "retries": float64(3)}}).Return(&MockBasedImageExtension{}, nil)
			},
		},
		{
			name: "the settings the plugin rejects",
			cfg:  extension.Configuration{Settings: map[string]any{}},
			setup: func(f *MockBasedFactory) {
				f.On("New", mock.Anything, mock.Anything).Return(nil, errors.Join(&extension.SettingError{Key: "url", Err: errors.New("required")}, &extension.SettingError{Key: "auth.token", Err: errors.New("required")}))
			},
			wantKey: []string{"url", "auth.token"},
			wantMsg: "url: required",
		},
		{
			name:    "settings that cannot be encoded",
			cfg:     extension.Configuration{Settings: map[string]any{"ch": make(chan int)}},
			setup:   func(*MockBasedFactory) {},
			wantMsg: "plugin: encode settings",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := &MockBasedFactory{}
			factory.On("Capabilities").Return(nil)
			factory.On("Metadata").Return(testMetadata)
			factory.On("Schema").Return(extension.Schema(nil))
			tt.setup(factory)
			c := connect(t, factory)

			// Act
			err := c.Configure(t.Context(), tt.cfg)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				assert.Equal(t, tt.wantKey, settingKeys(err))
				return
			}
			require.NoError(t, err)
			factory.AssertExpectations(t)
		})
	}
}

func TestExtensionClientConfigureRelaysTraces(t *testing.T) {
	// Arrange
	previous := otel.GetTracerProvider()
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	ext := &MockBasedImageExtension{}
	ext.On("ImageShouldExist", mock.Anything, mock.Anything).Return(func(extension.Request) extension.Response {
		_, span := otel.Tracer("acme").Start(t.Context(), "lookup") // as a plugin author would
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

func settingKeys(err error) []string {
	joined, ok := err.(interface{ Unwrap() []error })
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
	exists := extension.Capability{
		Expression:  expression.MustParse(`the image "{string}" should exist`),
		Operation:   imagePath,
		Description: "The image exists.",
		Example:     `the image "alpine" should exist`,
	}
	schema := extension.Schema{
		"url": {Type: extension.TypeString, Required: true, Description: "The registry."},
		"auth": {Type: extension.TypeObject, Attributes: extension.Schema{
			"token": {Type: extension.TypeString, Sensitive: true},
		}},
	}
	tests := []struct {
		name         string
		capabilities []extension.Capability
		schema       extension.Schema
		want         pluginCapabilities
		wantMsg      string
	}{
		{
			name:         "the plugin's sentences and the schema of its settings, before Configure",
			capabilities: []extension.Capability{exists},
			schema:       schema,
			want:         pluginCapabilities{sentences: []extension.Capability{exists}, schema: schema, metadata: testMetadata},
		},
		{name: "none", want: pluginCapabilities{sentences: []extension.Capability{}, metadata: testMetadata}},
		{
			name:         "a sentence Sauron cannot read",
			capabilities: []extension.Capability{{Expression: expression.Expression{Text: `job {Name}`}, Operation: "/acme.v1.Other/Job"}},
			wantMsg:      `plugin: capabilities: sentence "job {Name}": expression: invalid declaration`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			factory := &MockBasedFactory{}
			factory.On("Capabilities").Return(tt.capabilities)
			factory.On("Metadata").Return(testMetadata)
			factory.On("Schema").Return(tt.schema)
			c := connect(t, factory)

			// Act
			got, err := c.Capabilities(t.Context())

			// Assert
			factory.AssertNotCalled(t, "New", mock.Anything, mock.Anything)
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDecodeMetadata(t *testing.T) {
	tests := []struct {
		name    string
		in      *extensionpb.Metadata
		want    extension.Metadata
		wantMsg string
	}{
		{
			name: "full",
			in:   &extensionpb.Metadata{Name: "npm", Description: "Sentences for npm", Version: "0.3.1", Kind: "package"},
			want: extension.Metadata{Name: "npm", Description: "Sentences for npm", Version: "0.3.1", Kind: "package"},
		},
		{
			name: "no description",
			in:   &extensionpb.Metadata{Name: "npm", Version: "0.3.1"},
			want: extension.Metadata{Name: "npm", Version: "0.3.1"},
		},
		{name: "none", in: nil, wantMsg: "plugin: capabilities: metadata: name is required"},
		{name: "an empty name", in: &extensionpb.Metadata{Version: "0.3.1"}, wantMsg: "plugin: capabilities: metadata: name is required"},
		{name: "an empty version", in: &extensionpb.Metadata{Name: "npm"}, wantMsg: "plugin: capabilities: metadata: version is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got, err := (&extensionClient{}).decodeMetadata(in)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// A plugin written without the SDK, which checks no schema, may answer one of its own.
type foreignPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	extensionpb.UnimplementedExtensionServiceServer

	schema map[string]*extensionpb.Attribute
}

func (p *foreignPlugin) GRPCServer(_ *goplugin.GRPCBroker, s *grpc.Server) error {
	extensionpb.RegisterExtensionServiceServer(s, p)
	return nil
}

func (p *foreignPlugin) GRPCClient(context.Context, *goplugin.GRPCBroker, *grpc.ClientConn) (any, error) {
	return nil, errors.New("foreignPlugin only serves")
}

func (p *foreignPlugin) Capabilities(context.Context, *extensionpb.CapabilitiesRequest) (*extensionpb.CapabilitiesResponse, error) {
	return &extensionpb.CapabilitiesResponse{Schema: p.schema}, nil
}

func TestExtensionClientCapabilitiesRefusesASchema(t *testing.T) {
	tests := []struct {
		name    string
		schema  map[string]*extensionpb.Attribute
		wantMsg string
	}{
		{
			name:    "a name viper could never match",
			schema:  map[string]*extensionpb.Attribute{"authToken": {Type: extensionpb.Attribute_TYPE_STRING}},
			wantMsg: `plugin: capabilities: schema: attribute "authToken": a name is [a-z][a-z0-9_]*`,
		},
		{
			name: "a sensitive list and an object without attributes",
			schema: map[string]*extensionpb.Attribute{
				"hosts": {Type: extensionpb.Attribute_TYPE_STRING_LIST, Sensitive: true},
				"auth":  {Type: extensionpb.Attribute_TYPE_OBJECT},
			},
			wantMsg: "plugin: capabilities: schema: attribute \"auth\": an object has at least one attribute\n" +
				"schema: attribute \"hosts\": a list of strings cannot be sensitive",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			client, _ := goplugin.TestPluginGRPCConn(t, false, map[string]goplugin.Plugin{
				string(protocol.KindExtension): &bothSides{server: &foreignPlugin{schema: tt.schema}, client: extensionPlugin{}},
			})
			t.Cleanup(func() { _ = client.Close() })
			raw, err := client.Dispense(string(protocol.KindExtension))
			require.NoError(t, err)
			c, ok := raw.(*extensionClient)
			require.True(t, ok)

			// Act
			_, err = c.Capabilities(t.Context())

			// Assert
			assert.EqualError(t, err, tt.wantMsg)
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
		setup        func(*MockBasedImageExtension)
		unconfigured bool
		want         extension.Response
		wantCode     codes.Code
		wantMsg      string
	}{
		{
			name: "the operation at the path receives the request; its changes come back",
			req:  extension.Request{Method: imagePath, Arguments: []any{"x:1.0", "nexus"}, Input: extension.Input{Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: ref, Workflow: workflow, Files: extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"})}},
			setup: func(e *MockBasedImageExtension) {
				e.On("ImageShouldExist", mock.Anything, extension.Request{Method: imagePath, Arguments: []any{"x:1.0", "nexus"}, Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: ref, Workflow: workflow, Files: extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"})}).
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
			setup: func(e *MockBasedImageExtension) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).Return(extension.Response{Error: errors.New("no such image")}, nil)
			},
			want: extension.Response{Error: errors.New("no such image")},
		},
		{
			name: "a check that fails on a mismatch keeps what it expected and found",
			req:  extension.Request{Method: imagePath},
			setup: func(e *MockBasedImageExtension) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).
					Return(extension.Response{Error: &step.MismatchError{Expected: "1.0", Actual: "0.9", Err: errors.New("the image is 0.9")}}, nil)
			},
			want: extension.Response{Error: &step.MismatchError{Expected: "1.0", Actual: "0.9", Err: errors.New("the image is 0.9")}},
		},
		{
			name: "the operation errs",
			req:  extension.Request{Method: imagePath},
			setup: func(e *MockBasedImageExtension) {
				e.On("ImageShouldExist", mock.Anything, mock.Anything).Return(extension.Response{}, errBoom)
			},
			wantCode: codes.Unknown,
			wantMsg:  "boom",
		},
		{
			name:     "an operation the plugin does not serve",
			req:      extension.Request{Method: "/" + registryService + "/PackageShouldExist"},
			setup:    func(*MockBasedImageExtension) {},
			wantCode: codes.Unimplemented,
			wantMsg:  "unknown method PackageShouldExist",
		},
		{
			name:         "before Configure",
			req:          extension.Request{Method: imagePath},
			setup:        func(*MockBasedImageExtension) {},
			unconfigured: true,
			wantCode:     codes.FailedPrecondition,
			wantMsg:      "extension: not configured",
		},
		{
			name:    "a request that cannot be encoded",
			req:     extension.Request{Method: imagePath, Arguments: []any{make(chan int)}},
			setup:   func(*MockBasedImageExtension) {},
			wantMsg: "is not a placeholder's value",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ext := &MockBasedImageExtension{}
			tt.setup(ext)
			c := connect(t, factoryOf(ext))
			if !tt.unconfigured {
				require.NoError(t, c.Configure(t.Context(), extension.Configuration{}))
			}

			// Act
			got, err := c.Execute(t.Context(), tt.req)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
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
		name string
		kill bool
	}{
		{name: "stops the plugin", kill: true},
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
			assert.Equal(t, tt.kill, killed)
		})
	}
}

func TestExtensionPluginGRPCServer(t *testing.T) {
	// Arrange
	p := extensionPlugin{}

	// Act
	err := p.GRPCServer(nil, nil)

	// Assert
	assert.EqualError(t, err, "plugin: Sauron dispenses; the plugin serves")
}
