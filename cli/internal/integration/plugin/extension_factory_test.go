package plugin

import (
	"context"
	"errors"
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

	"github.com/delfimarime/hecate/plugin-sdk/extension"
	"github.com/delfimarime/hecate/plugin-sdk/protocol"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

// secretEnv is set in the tests' environment; the plugin process must not see it.
const secretEnv = "HECATE_TEST_SECRET"

// otelEnv is an OTEL_* variable set in the tests' environment; the plugin must not see
// it either: its spans go to Hecate's relay.
const otelEnv = "OTEL_EXPORTER_OTLP_HEADERS"

// TestMain makes the test binary its own plugin: started by GrpcBasedExtensionFactory, it finds
// go-plugin's magic cookie and serves servedFactory instead of running the tests.
func TestMain(m *testing.M) {
	if os.Getenv(protocol.Handshake.MagicCookieKey) == protocol.Handshake.MagicCookieValue {
		_ = extension.Serve(context.Background(), servedFactory(), extension.WithService(registryService, (*registry)(nil)))
		return
	}
	m.Run()
}

// servedFactory accepts settings with a url and rejects the rest. Its operation
// reports, as the "secret" value, what the plugin process sees of secretEnv.
func servedFactory() extension.Factory {
	ext := &registry{}
	ext.On("Capabilities", mock.Anything).Return([]extension.Capability{{Expression: expression.MustParse(`the image {string} should exist`), Operation: imagePath}}, nil)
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
	factory.On("New", mock.Anything, mock.MatchedBy(func(c extension.Configuration) bool { return c.Settings["url"] != nil })).Return(ext, nil)
	factory.On("New", mock.Anything, mock.Anything).Return(nil, &extension.SettingError{Key: "url", Err: errors.New("required")})
	return factory
}

func TestGrpcBasedExtensionFactoryNew(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name    string
		path    string
		cfg     extension.Configuration
		wantKey string
		wantErr bool
	}{
		{name: "a configured plugin", path: self, cfg: extension.Configuration{Settings: map[string]any{"url": "https://nexus.local"}}},
		{name: "settings the plugin rejects", path: self, cfg: extension.Configuration{Settings: map[string]any{}}, wantKey: "url", wantErr: true},
		{name: "no such binary", path: filepath.Join(t.TempDir(), "missing"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(secretEnv, "token")
			t.Setenv(otelEnv, "authorization=secret")
			relayed := &relayedSpans{}
			f := NewGrpcBasedExtensionFactory(tt.path, hclog.NewNullLogger(), relayed.relay, noop.NewTracerProvider())

			// Act
			ext, err := f.New(t.Context(), tt.cfg)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				var setting *extension.SettingError
				if tt.wantKey != "" && assert.ErrorAs(t, err, &setting) {
					assert.Equal(t, tt.wantKey, setting.Key)
				}
				return
			}
			require.NoError(t, err)
			t.Cleanup(func() { _ = ext.Close() })
			expressions, err := ext.Capabilities(t.Context())
			require.NoError(t, err)
			assert.Equal(t, []extension.Capability{{Expression: expression.MustParse(`the image {string} should exist`), Operation: imagePath}}, expressions)
			resp, err := ext.Execute(t.Context(), extension.Request{Method: imagePath})
			require.NoError(t, err)
			assert.Equal(t, []extension.Change{
				{Key: "secret", Value: "", Action: extension.ActionSet},
				{Key: "seen", Value: false, Action: extension.ActionSet},
				{Key: "otel", Value: "", Action: extension.ActionSet},
			}, resp.Changes, "the plugin inherits nothing of Hecate's environment")
			// otelgrpc ends the plugin's server span after the response is sent.
			assert.Eventually(t, func() bool { return slices.Contains(relayed.names(), strings.TrimPrefix(imagePath, "/")) },
				5*time.Second, 10*time.Millisecond, "the plugin's spans reach Hecate's relay")
		})
	}
}
