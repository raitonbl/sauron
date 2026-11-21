package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/go-hclog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/extension"
	pluginapi "github.com/delfimarime/hecate/cli/pkg/plugin"
)

// secretEnv is set in the tests' environment; the plugin process must not see it.
const secretEnv = "HECATE_TEST_SECRET"

// TestMain makes the test binary its own plugin: started by GrpcBasedExtensionFactory, it finds
// go-plugin's magic cookie and serves servedFactory instead of running the tests.
func TestMain(m *testing.M) {
	if os.Getenv(pluginapi.Handshake.MagicCookieKey) == pluginapi.Handshake.MagicCookieValue {
		_ = extension.Serve(servedFactory())
		return
	}
	m.Run()
}

// servedFactory accepts settings with a url and rejects the rest. Its extension
// reports, as the "secret" value, what the plugin process sees of secretEnv.
func servedFactory() extension.Factory {
	ext := &extension.MockBasedExtension{}
	ext.On("Capabilities", mock.Anything).Return([]extension.Expression{{Pattern: `^the image "([^"]*)" should exist$`, Operation: "image"}}, nil)
	ext.On("Execute", mock.Anything, mock.Anything).Return(func(extension.Request) extension.Response {
		secret, ok := os.LookupEnv(secretEnv)
		return extension.Response{Input: extension.Input{Values: map[string]any{"secret": secret, "seen": ok}}}
	}, nil)
	ext.On("Close").Return(nil)
	factory := &extension.MockBasedFactory{}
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
			f := NewGrpcBasedExtensionFactory(tt.path, hclog.NewNullLogger())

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
			assert.Equal(t, []extension.Expression{{Pattern: `^the image "([^"]*)" should exist$`, Operation: "image"}}, expressions)
			resp, err := ext.Execute(t.Context(), extension.Request{Method: "image"})
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"secret": "", "seen": false}, resp.Values, "the plugin inherits none of Hecate's environment")
		})
	}
}
