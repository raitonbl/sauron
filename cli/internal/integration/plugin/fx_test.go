package plugin

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
)

// graph is what the base graph gives the plugins, with cfg, and opts.
func graph(cfg config.Configuration, opts ...fx.Option) fx.Option {
	return fx.Options(
		fx.NopLogger,
		fx.Supply(cfg, zap.NewNop()),
		fx.Supply(fx.Annotate(noop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Provide(func() telemetry.Relay { return nil }),
		NewFxOptions(),
		fx.Options(opts...),
	)
}

// TestWithConfigure checks that only a graph built with WithConfigure sends the
// plugins their settings, once each, and that every launched plugin stops with the
// application either way. The configuring graph has nothing else that needs the
// GrpcRegistry, as run's, so WithConfigure alone must build it.
func TestWithConfigure(t *testing.T) {
	tests := []struct {
		name          string
		opts          []fx.Option
		wantConfigure bool
	}{
		{name: "a graph that only reads the sentences", opts: []fx.Option{fx.Invoke(func(*GrpcRegistry) {})}},
		{name: "a graph that configures", opts: []fx.Option{WithConfigure()}, wantConfigure: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := t.TempDir()
			plugins := map[string]config.Plugin{}
			exts := map[string]*MockBasedExtension{}
			factories := map[string]*MockBasedExtensionFactory{}
			for _, name := range []string{"deployer", "registry"} {
				write(t, filepath.Join(home, "plugin", name), 0o755)
				plugins[name] = config.Plugin{File: name, Settings: map[string]any{"name": name}}
				exts[name] = capable(`the ` + name + ` holds`)
				if tt.wantConfigure {
					exts[name].On("Configure", mock.Anything, extension.Configuration{Settings: map[string]any{"name": name}}).Return(nil).Once()
				}
				factories[name] = &MockBasedExtensionFactory{}
				factories[name].On("Launch").Return(exts[name], nil).Once()
			}
			app := fxtest.New(t,
				graph(config.Configuration{Home: home, Plugins: plugins}, tt.opts...),
				fx.Decorate(func(launcher) launcher {
					return func(name, _ string) ExtensionFactory { return factories[name] }
				}),
			)

			// Act
			app.RequireStart().RequireStop()

			// Assert
			for name, ext := range exts {
				factories[name].AssertExpectations(t)
				ext.AssertExpectations(t)
				ext.AssertCalled(t, "Close")
				if !tt.wantConfigure {
					ext.AssertNotCalled(t, "Configure", mock.Anything, mock.Anything)
				}
			}
		})
	}
}
