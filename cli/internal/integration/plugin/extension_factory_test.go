package plugin

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/protocol"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// secretEnv is set in the tests' environment; the plugin process must not see it.
const secretEnv = "SAURON_TEST_SECRET"

// otelEnv is an OTEL_* variable set in the tests' environment; the plugin must not see
// it either: its spans go to Sauron's relay.
const otelEnv = "OTEL_EXPORTER_OTLP_HEADERS"

// TestMain makes the test binary its own plugin: started by Sauron, it finds go-plugin's
// magic cookie and runs only TestServePlugin, so the plugin serves on a test's ctx.
func TestMain(m *testing.M) {
	if servingPlugin() {
		flag.Parse()
		_ = flag.Set("test.run", "^TestServePlugin$")
	}
	m.Run()
}

func servingPlugin() bool {
	return os.Getenv(protocol.Handshake.MagicCookieKey) == protocol.Handshake.MagicCookieValue
}

// TestServePlugin is the plugin process, which serves servedFactory; it runs only there.
func TestServePlugin(t *testing.T) {
	if !servingPlugin() {
		t.Skip("only the plugin process serves")
	}
	_ = extension.Serve(t.Context(), servedFactory(), extension.WithService(registryService, (*registry)(nil)))
}

// servedFactory declares one sentence, accepts settings with a url and rejects the
// rest. Its operation reports, as the "secret" value, what the plugin process sees of
// secretEnv.
func servedFactory() extension.Factory {
	ext := &registry{}
	ext.On("ImageShouldExist", mock.Anything, mock.Anything).Return(func(extension.Request) extension.Response {
		secret, ok := os.LookupEnv(secretEnv)
		return extension.Response{Changes: []extension.Change{
			{Key: "secret", Value: secret, Action: extension.ActionSet},
			{Key: "seen", Value: ok, Action: extension.ActionSet},
			{Key: "otel", Value: os.Getenv(otelEnv), Action: extension.ActionSet},
		}}
	}, nil)
	ext.On("Close").Return(nil)
	factory := &MockBasedFactory{}
	factory.On("Capabilities").Return([]extension.Capability{{Expression: expression.MustParse(`the image "{string}" should exist`), Operation: imagePath}})
	factory.On("New", mock.Anything, mock.MatchedBy(func(c extension.Configuration) bool { return c.Settings["url"] != nil })).Return(ext, nil)
	factory.On("New", mock.Anything, mock.Anything).Return(nil, &extension.SettingError{Key: "url", Err: errors.New("required")})
	return factory
}

func TestGrpcBasedExtensionFactoryLaunch(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name string
		path string
		// hostVersion, when set, is the protocol version this process speaks; the plugin
		// keeps the SDK's.
		hostVersion uint
		wantErr     string
	}{
		{name: "a plugin, which declares its sentences and refuses operations before Configure", path: self},
		{name: "no such binary", path: filepath.Join(t.TempDir(), "missing"), wantErr: "plugin: start"},
		{
			name:        "a host of protocol 2, which configured before reading the sentences",
			path:        self,
			hostVersion: 2,
			wantErr:     "Plugin version: 4, Client versions: [2]",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			if tt.hostVersion != 0 {
				saved := protocol.Handshake
				t.Cleanup(func() { protocol.Handshake = saved })
				protocol.Handshake.ProtocolVersion = tt.hostVersion
			}
			f := NewGrpcBasedExtensionFactory(tt.path, hclog.NewNullLogger(), nil, noop.NewTracerProvider())

			// Act
			ext, err := f.Launch()

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = ext.Close() })
			capabilities, err := ext.Capabilities(t.Context())
			require.NoError(t, err)
			assert.Equal(t, []extension.Capability{{Expression: expression.MustParse(`the image "{string}" should exist`), Operation: imagePath}}, capabilities)
			_, err = ext.Execute(t.Context(), extension.Request{Method: imagePath})
			assert.Equal(t, codes.FailedPrecondition, status.Code(errors.Unwrap(err)))
		})
	}
}

func TestGrpcBasedExtensionFactoryLaunchThenConfigure(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name    string
		cfg     extension.Configuration
		wantKey string
	}{
		{name: "settings the plugin accepts", cfg: extension.Configuration{Settings: map[string]any{"url": "https://nexus.local"}}},
		{name: "settings the plugin rejects", cfg: extension.Configuration{Settings: map[string]any{}}, wantKey: "url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(secretEnv, "token")
			t.Setenv(otelEnv, "authorization=secret")
			relayed := &relayedSpans{}
			ext, err := NewGrpcBasedExtensionFactory(self, hclog.NewNullLogger(), relayed.relay, noop.NewTracerProvider()).Launch()
			require.NoError(t, err)
			t.Cleanup(func() { _ = ext.Close() })

			// Act
			err = ext.Configure(t.Context(), tt.cfg)

			// Assert
			if tt.wantKey != "" {
				var setting *extension.SettingError
				if assert.ErrorAs(t, err, &setting) {
					assert.Equal(t, tt.wantKey, setting.Key)
				}
				return
			}
			require.NoError(t, err)
			resp, err := ext.Execute(t.Context(), extension.Request{Method: imagePath})
			require.NoError(t, err)
			assert.Equal(t, []extension.Change{
				{Key: "secret", Value: "", Action: extension.ActionSet},
				{Key: "seen", Value: false, Action: extension.ActionSet},
				{Key: "otel", Value: "", Action: extension.ActionSet},
			}, resp.Changes, "the plugin inherits nothing of Sauron's environment")
			// otelgrpc ends the plugin's server span after the response is sent.
			assert.Eventually(t, func() bool { return slices.Contains(relayed.names(), strings.TrimPrefix(imagePath, "/")) },
				5*time.Second, 10*time.Millisecond, "the plugin's spans reach Sauron's relay")
		})
	}
}
