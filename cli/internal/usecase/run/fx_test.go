package run

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
	orchestratormock "github.com/delfimarime/sauron/cli/internal/engine/orchestrator/mock"
	"github.com/delfimarime/sauron/cli/internal/usecase"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/protocol"
)

const testService = "acme.test.v1.TestService"

// errRefused is what the test plugin answers when it is configured with settings.
var errRefused = errors.New("refused")

// refusingFactory takes no settings, so its Configure fails when it is sent some.
type refusingFactory struct{}

func (refusingFactory) Capabilities() []extension.Capability { return nil }

func (refusingFactory) New(_ context.Context, c extension.Configuration) (extension.Extension, error) {
	if len(c.Settings) > 0 {
		return nil, errRefused
	}
	return noop{}, nil
}

// noop is the one extension the test plugin serves.
type noop struct{}

func (noop) Close() error { return nil }

func (noop) Check(context.Context, extension.Request) (extension.Response, error) {
	return extension.Response{}, nil
}

// TestMain makes the test binary a plugin: started by Sauron, it finds go-plugin's
// magic cookie and serves refusingFactory instead of running the tests.
func TestMain(m *testing.M) {
	if os.Getenv(protocol.Handshake.MagicCookieKey) == protocol.Handshake.MagicCookieValue {
		_ = extension.Serve(context.Background(), refusingFactory{}, extension.WithService(testService, (*noop)(nil)))
		return
	}
	m.Run()
}

// graph is what the base graph gives the use case.
func graph(cfg config.Configuration) fx.Option {
	return fx.Options(
		fx.NopLogger,
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Supply(cfg, zap.NewNop()),
		fx.Provide(
			func() orchestrator.Orchestrator { return &orchestratormock.MockBasedOrchestrator{} },
			func() telemetry.Relay { return nil },
		),
	)
}

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var uc usecase.UseCase[Request, *Result]
	app := fx.New(graph(config.Configuration{}), NewFxOptions(), fx.Populate(&uc))

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}

// TestNewFxOptionsConfiguresThePlugins checks run sends each plugin its settings when
// the application starts: the test plugin refuses any, and run fails before a scenario.
func TestNewFxOptionsConfiguresThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name     string
		settings map[string]any
		wantErr  string
	}{
		{name: "settings the plugin takes"},
		{name: "settings the plugin refuses", settings: map[string]any{"url": "x"}, wantErr: `plugin "p": ` + errRefused.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Plugins: map[string]config.Plugin{"p": {File: self, Settings: tt.settings}}}
			var uc usecase.UseCase[Request, *Result]
			app := fx.New(graph(cfg), NewFxOptions(), fx.Populate(&uc))
			require.NoError(t, app.Err())

			// Act
			err := app.Start(t.Context())

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.NoError(t, app.Stop(t.Context()))
		})
	}
}
