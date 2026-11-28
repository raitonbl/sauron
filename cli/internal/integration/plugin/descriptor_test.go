package plugin

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

var vaultMetadata = extension.Metadata{Name: "vault", Description: "Reads secrets", Version: "0.3.1"}

// vaultExtension reports vaultSchema and metadata.
func vaultExtension(metadata extension.Metadata) *MockBasedExtension {
	ext := &MockBasedExtension{}
	ext.On("Capabilities", mock.Anything).Return(pluginCapabilities{schema: vaultSchema, metadata: metadata}, nil)
	ext.On("Close").Return(nil)
	return ext
}

// describedApp is a graph of plugins of vaultSchema, by alias, with the given settings and
// environment; descriptors is populated from it.
func describedApp(t *testing.T, settings map[string]map[string]any, environment map[string]string, descriptors *Descriptors, opts ...fx.Option) *fx.App {
	t.Helper()
	home := t.TempDir()
	plugins := map[string]config.Plugin{}
	exts := map[string]*MockBasedExtension{}
	for alias, s := range settings {
		write(t, filepath.Join(home, "plugin", alias), 0o755)
		plugins[alias] = config.Plugin{File: alias, Settings: s}
		exts[alias] = vaultExtension(vaultMetadata)
	}
	cfg := config.Configuration{Home: home, EnvPrefix: "SAURON", Plugins: plugins, PluginEnvironment: environment}
	app := fx.New(
		graph(cfg, opts...),
		fx.Decorate(func(launcher) launcher {
			return func(alias, _ string) (pluginExtension, error) { return exts[alias], nil }
		}),
		fx.Populate(descriptors),
	)
	require.NoError(t, app.Err())
	return app
}

var (
	vaultSettings = map[string]any{
		"name": "x", "retries": 3, "hosts": []any{"a", "b"},
		"auth": map[string]any{"url": "https://vault.local"},
	}
	vaultSecrets = map[string]string{"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token", "SAURON_PLUGIN_VAULT_AUTH_PIN": "4242"}
)

func TestDescriptors(t *testing.T) {
	tests := []struct {
		name        string
		settings    map[string]map[string]any
		environment map[string]string
		opts        []fx.Option
		want        []Descriptor
	}{
		{
			name:        "metadata and settings by dotted path, sorted",
			settings:    map[string]map[string]any{"vault": vaultSettings},
			environment: vaultSecrets,
			want: []Descriptor{{
				Alias: "vault", Name: "vault", Description: "Reads secrets", Version: "0.3.1",
				Settings: []Setting{
					{Key: "auth.pin", Sensitive: true},
					{Key: "auth.token", Sensitive: true},
					{Key: "auth.url", Value: "https://vault.local"},
					{Key: "hosts", Value: []any{"a", "b"}},
					{Key: "name", Value: "x"},
					{Key: "retries", Value: float64(3)},
				},
			}},
		},
		{
			name:     "unset settings are not listed",
			settings: map[string]map[string]any{"vault": nil},
			want:     []Descriptor{{Alias: "vault", Name: "vault", Description: "Reads secrets", Version: "0.3.1"}},
		},
		{
			name: "a registered secret inside a non-sensitive value is masked",
			settings: map[string]map[string]any{"vault": {
				"name": "https://u:s3cret-token@h", "hosts": []any{"s3cret-token.local"},
				"auth": map[string]any{"url": "https://vault.local"},
			}},
			environment: map[string]string{"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token"},
			want: []Descriptor{{
				Alias: "vault", Name: "vault", Description: "Reads secrets", Version: "0.3.1",
				Settings: []Setting{
					{Key: "auth.token", Sensitive: true},
					{Key: "auth.url", Value: "https://vault.local"},
					{Key: "hosts", Value: []any{"***.local"}},
					{Key: "name", Value: "https://u:***@h"},
				},
			}},
		},
		{
			name:     "two aliases, one binary",
			settings: map[string]map[string]any{"b": {"retries": 2}, "a": {"retries": 1}},
			want: []Descriptor{
				{Alias: "a", Name: "vault", Description: "Reads secrets", Version: "0.3.1", Settings: []Setting{{Key: "retries", Value: float64(1)}}},
				{Alias: "b", Name: "vault", Description: "Reads secrets", Version: "0.3.1", Settings: []Setting{{Key: "retries", Value: float64(2)}}},
			},
		},
		{
			name:        "settings not checked",
			settings:    map[string]map[string]any{"vault": vaultSettings},
			environment: vaultSecrets,
			opts:        []fx.Option{WithoutSettings()},
			want:        []Descriptor{{Alias: "vault", Name: "vault", Description: "Reads secrets", Version: "0.3.1"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var descriptors Descriptors
			app := describedApp(t, tt.settings, tt.environment, &descriptors, tt.opts...)
			require.NoError(t, app.Start(t.Context()))

			// Act
			got := descriptors()
			stopErr := app.Stop(t.Context())

			// Assert
			require.NoError(t, stopErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDescriptorsBeforeStartAndAfterStop(t *testing.T) {
	// Arrange
	var descriptors Descriptors
	app := describedApp(t, map[string]map[string]any{"vault": vaultSettings}, vaultSecrets, &descriptors)

	// Act
	beforeStart := descriptors()
	require.NoError(t, app.Start(t.Context()))
	started := descriptors()
	require.NoError(t, app.Stop(t.Context()))
	afterStop := descriptors()

	// Assert
	assert.Nil(t, beforeStart)
	assert.Len(t, started, 1)
	assert.Nil(t, afterStop)
}

func TestDescriptorsHoldNoSensitiveValue(t *testing.T) {
	// Arrange
	var descriptors Descriptors
	app := describedApp(t, map[string]map[string]any{"vault": vaultSettings}, vaultSecrets, &descriptors)
	require.NoError(t, app.Start(t.Context()))

	// Act
	got := descriptors()
	text := fmt.Sprintf("%#v", got)
	stopErr := app.Stop(t.Context())

	// Assert
	require.NoError(t, stopErr)
	assert.NotContains(t, text, "s3cret-token")
	assert.NotContains(t, text, "4242")
	sensitive := 0
	for _, d := range got {
		for _, s := range d.Settings {
			if s.Sensitive {
				sensitive++
				assert.Nil(t, s.Value, s.Key)
			}
		}
	}
	assert.Equal(t, 2, sensitive)
}

func TestDescriptorsAreCopies(t *testing.T) {
	// Arrange
	var descriptors Descriptors
	app := describedApp(t, map[string]map[string]any{"vault": vaultSettings}, nil, &descriptors)
	require.NoError(t, app.Start(t.Context()))
	hosts := func(ds []Descriptor) []any {
		for _, s := range ds[0].Settings {
			if s.Key == "hosts" {
				list, _ := s.Value.([]any)
				return list
			}
		}
		return nil
	}

	// Act
	hosts(descriptors())[0] = "x"
	got := hosts(descriptors())
	stopErr := app.Stop(t.Context())

	// Assert
	require.NoError(t, stopErr)
	assert.Equal(t, []any{"a", "b"}, got)
}

func TestValueAt(t *testing.T) {
	values := map[string]any{"name": "x", "auth": map[string]any{"url": "u"}}
	tests := []struct {
		name   string
		path   string
		want   any
		wantOK bool
	}{
		{name: "a top-level value", path: "name", want: "x", wantOK: true},
		{name: "a nested value", path: "auth.url", want: "u", wantOK: true},
		{name: "an absent value", path: "auth.token"},
		{name: "below a value that is not an object", path: "name.first"},
		{name: "below an absent object", path: "tls.cert"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, ok := valueAt(values, tt.path)

			// Assert
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}
