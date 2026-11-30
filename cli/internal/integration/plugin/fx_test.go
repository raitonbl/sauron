package plugin

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	var plugins service.PluginService

	// Act
	app := fx.New(graph(config.Configuration{Home: t.TempDir()}), fx.Populate(&plugins))

	// Assert
	require.NoError(t, app.Err())
	assert.NotNil(t, plugins)
}

// TestWithConfigure checks that only a graph built with WithConfigure sends the
// plugins their settings, once each, and that every launched plugin stops with the
// application either way. The configuring graph has nothing else that needs the
// grpcRegistry, as run's, so WithConfigure alone must build it.
func TestWithConfigure(t *testing.T) {
	tests := []struct {
		name          string
		opts          []Option
		extra         []fx.Option
		wantConfigure bool
	}{
		{name: "a graph that only reads the sentences", extra: []fx.Option{fx.Invoke(func(*grpcRegistry) {})}},
		{name: "a graph that configures", opts: []Option{WithConfigure()}, wantConfigure: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			plugins := map[string]config.Plugin{}
			exts := map[string]*MockBasedExtension{}
			var mu sync.Mutex
			launches := map[string]int{}
			for _, alias := range []string{"deployer", "registry"} {
				write(t, filepath.Join(home, "plugin", alias), 0o755)
				plugins[alias] = config.Plugin{File: alias, Settings: map[string]any{"name": alias}}
				exts[alias] = capable(`the ` + alias + ` holds`)
				if tt.wantConfigure {
					exts[alias].On("Configure", mock.Anything, extension.Configuration{Settings: map[string]any{"name": alias}}).Return(nil).Once()
				}
			}
			app := fxtest.New(t,
				graph(config.Configuration{Home: home, Plugins: plugins}, tt.opts...),
				fx.Options(tt.extra...),
				fx.Decorate(func(launcher) launcher {
					return func(alias, _ string) (pluginExtension, error) {
						mu.Lock()
						defer mu.Unlock()
						launches[alias]++
						return exts[alias], nil
					}
				}),
			)

			// Act
			app.RequireStart().RequireStop()

			// Assert
			for alias, ext := range exts {
				assert.Equal(t, 1, launches[alias], alias)
				ext.AssertExpectations(t)
				ext.AssertCalled(t, "Close")
				if !tt.wantConfigure {
					ext.AssertNotCalled(t, "Configure", mock.Anything, mock.Anything)
				}
			}
		})
	}
}

// TestWithoutSettings checks that only a graph built with WithoutSettings starts with
// settings the schema refuses and a variable that names no setting: it neither checks
// nor reads them.
func TestWithoutSettings(t *testing.T) {
	tests := []struct {
		name    string
		opts    []Option
		wantMsg string
	}{
		{
			name:    "a graph that checks the settings",
			wantMsg: "SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin\nplugin \"registry\": settings: tokn: unknown attribute",
		},
		{name: "a graph without the settings stage", opts: []Option{WithoutSettings()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			write(t, filepath.Join(home, "plugin", "registry"), 0o755)
			ext := capable(`the registry holds`)
			cfg := config.Configuration{
				Home: home, EnvPrefix: "SAURON",
				Plugins:           map[string]config.Plugin{"registry": {File: "registry", Settings: map[string]any{"tokn": "x"}}},
				PluginEnvironment: map[string]string{"SAURON_PLUGIN_GONE_TOKEN": "s3cret-stale"},
			}
			app := fx.New(
				graph(cfg, tt.opts...),
				fx.Invoke(func(*grpcRegistry) {}),
				fx.Decorate(func(launcher) launcher {
					return func(string, string) (pluginExtension, error) { return ext, nil }
				}),
			)

			// Act
			err := app.Start(t.Context())

			// Assert
			ext.AssertNotCalled(t, "Configure", mock.Anything, mock.Anything)
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				ext.AssertCalled(t, "Close")
				return
			}
			require.NoError(t, err)
			assert.NoError(t, app.Stop(t.Context()))
		})
	}
}
