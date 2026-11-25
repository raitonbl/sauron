package plugin

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
)

// TestWithConfigure checks that only a graph built with WithConfigure sends the
// plugins their settings, once each, and that every launched plugin stops with the
// application either way. The configureOnStart graph has nothing else that needs the
// grpcRegistry, as run's, so WithConfigure alone must build it.
func TestWithConfigure(t *testing.T) {
	tests := []struct {
		name          string
		opts          []fx.Option
		wantConfigure bool
	}{
		{name: "a graph that only reads the sentences", opts: []fx.Option{fx.Invoke(func(*grpcRegistry) {})}},
		{name: "a graph that configures", opts: []fx.Option{WithConfigure()}, wantConfigure: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			plugins := map[string]config.Plugin{}
			exts := map[string]*MockBasedExtension{}
			var mu sync.Mutex
			launches := map[string]int{}
			for _, name := range []string{"deployer", "registry"} {
				write(t, filepath.Join(home, "plugin", name), 0o755)
				plugins[name] = config.Plugin{File: name, Settings: map[string]any{"name": name}}
				exts[name] = capable(`the ` + name + ` holds`)
				if tt.wantConfigure {
					exts[name].On("Configure", mock.Anything, extension.Configuration{Settings: map[string]any{"name": name}}).Return(nil).Once()
				}
			}
			app := fxtest.New(t,
				graph(config.Configuration{Home: home, Plugins: plugins}, tt.opts...),
				fx.Decorate(func(launcher) launcher {
					return func(name, _ string) (pluginExtension, error) {
						mu.Lock()
						defer mu.Unlock()
						launches[name]++
						return exts[name], nil
					}
				}),
			)

			// Act
			app.RequireStart().RequireStop()

			// Assert
			for name, ext := range exts {
				assert.Equal(t, 1, launches[name], name)
				ext.AssertExpectations(t)
				ext.AssertCalled(t, "Close")
				if !tt.wantConfigure {
					ext.AssertNotCalled(t, "Configure", mock.Anything, mock.Anything)
				}
			}
		})
	}
}
