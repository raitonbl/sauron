package plugin

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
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
	return serve(t, factory, relay, extension.WithService(registryService, (*registry)(nil)))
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
	ext := &registry{}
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
	tests := []struct {
		name         string
		capabilities []extension.Capability
		want         []extension.Capability
		wantMsg      string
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
			wantMsg:      `plugin: capabilities: sentence "job {Name}": expression: invalid declaration`,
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
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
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
		wantMsg      string
	}{
		{
			name: "the operation at the path receives the request; its changes come back",
			req:  extension.Request{Method: imagePath, Arguments: []any{"x:1.0", "nexus"}, Input: extension.Input{Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: ref, Workflow: workflow, Files: extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"})}},
			setup: func(e *registry) {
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
			wantMsg:  "boom",
		},
		{
			name:     "an operation the plugin does not serve",
			req:      extension.Request{Method: "/" + registryService + "/PackageShouldExist"},
			setup:    func(*registry) {},
			wantCode: codes.Unimplemented,
			wantMsg:  "unknown method PackageShouldExist",
		},
		{
			name:         "before Configure",
			req:          extension.Request{Method: imagePath},
			setup:        func(*registry) {},
			unconfigured: true,
			wantCode:     codes.FailedPrecondition,
			wantMsg:      "extension: not configured",
		},
		{
			name:    "a request that cannot be encoded",
			req:     extension.Request{Method: imagePath, Arguments: []any{make(chan int)}},
			setup:   func(*registry) {},
			wantMsg: "is not a placeholder's value",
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
