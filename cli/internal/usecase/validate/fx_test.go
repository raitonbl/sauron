package validate

import (
	"context"
	"os"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/app/telemetry"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	orchestratormock "github.com/delfimarime/hecate/cli/internal/engine/orchestrator/mock"
	"github.com/delfimarime/hecate/cli/internal/usecase"
	"github.com/delfimarime/hecate/plugin-sdk/extension"
	"github.com/delfimarime/hecate/plugin-sdk/protocol"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
)

const deployerService = "acme.deployer.v1.DeployerService"

// deployer is a plugin whose one sentence takes the custom placeholder {environment}.
type deployer struct{}

func (*deployer) Close() error { return nil }

func (*deployer) Capabilities(context.Context) ([]extension.Capability, error) {
	return []extension.Capability{{Expression: expression.MustParse(`deploy to {environment}`), Operation: "/" + deployerService + "/Deploy"}}, nil
}

func (*deployer) Deploy(context.Context, extension.Request, string) (extension.Response, error) {
	return extension.Response{}, nil
}

type deployerFactory struct{}

func (deployerFactory) New(context.Context, extension.Configuration) (extension.Extension, error) {
	return &deployer{}, nil
}

// TestMain makes the test binary a plugin: started by Hecate, it finds go-plugin's
// magic cookie and serves the deployer instead of running the tests.
func TestMain(m *testing.M) {
	if os.Getenv(protocol.Handshake.MagicCookieKey) == protocol.Handshake.MagicCookieValue {
		_ = extension.Serve(context.Background(), deployerFactory{}, extension.WithService(deployerService, (*deployer)(nil)))
		return
	}
	m.Run()
}

// graph is what the base graph gives the use case, with cfg, fs and discovery.
func graph(cfg config.Configuration, fs afero.Fs, discovery orchestrator.Discovery) fx.Option {
	return fx.Options(
		fx.Supply(fx.Annotate(noop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.NopLogger,
		fx.Supply(cfg, zap.NewNop()),
		fx.Provide(
			func() afero.Fs { return fs },
			func() orchestrator.Discovery { return discovery },
			func() telemetry.Relay { return nil },
		),
		language.NewFxOptions(),
	)
}

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var uc usecase.UseCase[Request, *Result]
	app := fx.New(graph(config.Configuration{}, afero.NewMemMapFs(), &orchestratormock.MockBasedDiscovery{}), NewFxOptions(), fx.Populate(&uc))

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}

// TestNewFxOptionsStartsThePlugins checks validate starts the plugins, so their
// sentences are resolved against the configuration's custom types.
func TestNewFxOptionsStartsThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name    string
		types   map[string]config.Type
		wantErr string
	}{
		{name: "the configuration defines the plugin's custom type", types: map[string]config.Type{"environment": {Type: config.TypeString}}},
		{name: "the configuration does not define it", wantErr: `plugin "deployer": sentence "deploy to {environment}": runtime: "deploy to {environment}": {environment} is not a type the configuration defines`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Plugins: map[string]config.Plugin{"deployer": {File: self}}, Types: tt.types}
			var uc usecase.UseCase[Request, *Result]
			app := fx.New(graph(cfg, afero.NewMemMapFs(), &orchestratormock.MockBasedDiscovery{}), NewFxOptions(), fx.Populate(&uc))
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

// TestNewFxOptionsChecksCustomValues runs validate end to end with the plugin started:
// a literal value its custom type refuses is reported, a dynamic value is not checked.
func TestNewFxOptionsChecksCustomValues(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name    string
		step    string
		wantErr string
	}{
		{name: "a value the type takes", step: `deploy to "prod"`},
		{name: "a value the type refuses", step: `deploy to "Prod"`, wantErr: `validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$`},
		{name: "a dynamic value is known only when the step runs", step: `deploy to "{{ .Values.env }}"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := afero.NewMemMapFs()
			require.NoError(t, afero.WriteFile(fs, "a.feature", []byte("Feature: x\n  Scenario: y\n    Then "+tt.step+"\n"), 0o600))
			src := language.Source{Path: "a.feature", Rel: "a.feature"}
			discovery := &orchestratormock.MockBasedDiscovery{}
			discovery.On("Discover", mock.Anything, []string{"a.feature"}).Return([]orchestrator.Unit{{Path: "a.feature", Sources: []language.Source{src}}}, nil).Once()
			cfg := config.Configuration{
				Plugins: map[string]config.Plugin{"deployer": {File: self}},
				Types:   map[string]config.Type{"environment": {Type: config.TypeString, Pattern: "^[a-z]+$"}},
			}
			var uc usecase.UseCase[Request, *Result]
			app := fx.New(graph(cfg, fs, discovery), NewFxOptions(), fx.Populate(&uc))
			require.NoError(t, app.Start(t.Context()))
			t.Cleanup(func() { assert.NoError(t, app.Stop(context.WithoutCancel(t.Context()))) })

			// Act
			got, err := uc.Execute(t.Context(), Request{Paths: []string{"a.feature"}})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Units, 1)
			require.Len(t, got.Units[0].Features, 1)
			if tt.wantErr == "" {
				assert.NoError(t, got.Units[0].Features[0].Err)
				return
			}
			assert.EqualError(t, got.Units[0].Features[0].Err, tt.wantErr)
		})
	}
}
