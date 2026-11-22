package usecase

import (
	"context"
	"os"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/engine/language"
	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
	orchestratormock "github.com/delfimarime/sauron/cli/internal/engine/orchestrator/mock"
)

// runGraph is what the base graph gives the use case.
func runGraph(cfg config.Configuration) fx.Option {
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

func TestNewRunFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[RunRequest, *RunResult]
	app := fx.New(runGraph(config.Configuration{}), NewRunFxOptions(), fx.Populate(&uc))

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}

// TestNewRunFxOptionsConfiguresThePlugins checks run sends each plugin its settings when
// the application starts: the test plugin refuses the setting `refuse`, and run fails before a scenario.
func TestNewRunFxOptionsConfiguresThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name     string
		settings map[string]any
		wantErr  string
	}{
		{name: "settings the plugin takes"},
		{name: "settings the plugin refuses", settings: map[string]any{refuse: "refused"}, wantErr: `plugin "p": refused`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Plugins: map[string]config.Plugin{"p": {File: self, Settings: tt.settings}}}
			var uc UseCase[RunRequest, *RunResult]
			app := fx.New(runGraph(cfg), NewRunFxOptions(), fx.Populate(&uc))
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

// validateGraph is what the base validateGraph gives the use case, with cfg, fs and discovery.
func validateGraph(cfg config.Configuration, fs afero.Fs, discovery orchestrator.Discovery) fx.Option {
	return fx.Options(
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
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

func TestNewValidateFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[ValidateRequest, *ValidateResult]
	app := fx.New(validateGraph(config.Configuration{}, afero.NewMemMapFs(), &orchestratormock.MockBasedDiscovery{}), NewValidateFxOptions(), fx.Populate(&uc))

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}

// TestNewValidateFxOptionsStartsThePlugins checks validate starts the plugins, so their
// sentences are resolved against the configuration's custom types, without
// configuring them.
func TestNewValidateFxOptionsStartsThePlugins(t *testing.T) {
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
			cfg := config.Configuration{Plugins: map[string]config.Plugin{"deployer": {File: self, Settings: map[string]any{refuse: errConfigured.Error()}}}, Types: tt.types}
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fx.New(validateGraph(cfg, afero.NewMemMapFs(), &orchestratormock.MockBasedDiscovery{}), NewValidateFxOptions(), fx.Populate(&uc))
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

// TestNewValidateFxOptionsChecksCustomValues runs validate end to end with the plugin started:
// a literal value its custom type refuses is reported, a dynamic value is not checked.
func TestNewValidateFxOptionsChecksCustomValues(t *testing.T) {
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
				Plugins: map[string]config.Plugin{"deployer": {File: self, Settings: map[string]any{refuse: errConfigured.Error()}}},
				Types:   map[string]config.Type{"environment": {Type: config.TypeString, Pattern: "^[a-z]+$"}},
			}
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fx.New(validateGraph(cfg, fs, discovery), NewValidateFxOptions(), fx.Populate(&uc))
			require.NoError(t, app.Start(t.Context()))
			t.Cleanup(func() { assert.NoError(t, app.Stop(context.WithoutCancel(t.Context()))) })

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Paths: []string{"a.feature"}})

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

// TestNewValidateFxOptionsChecksCoreSentences runs validate end to end on Sauron's own
// sentences: a literal value of a built-in type is checked like a custom one, and a
// Git-only sentence is reported when the engine is not the repository's own CI.
func TestNewValidateFxOptionsChecksCoreSentences(t *testing.T) {
	argo := config.Configuration{
		Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "revision"}},
		EngineName: "argo",
	}
	tests := []struct {
		name    string
		cfg     config.Configuration
		step    string
		wantErr string
	}{
		{name: "a status it takes", step: "the workflow status should be SUCCEEDED"},
		{name: "a status it refuses", step: "the workflow status should be DONE", wantErr: `validate: line 2: scenario "y": "the workflow status should be DONE": {status} "DONE": service: unknown status: "DONE"`},
		{name: "a Git-only step on the repository's own CI", step: "a workflow should be triggered"},
		{name: "a Git-only step on another engine", cfg: argo, step: "a workflow should be triggered", wantErr: `validate: line 2: scenario "y": "a workflow should be triggered": integration: `},
		{name: "a step no sentence matches", step: "anything at all"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := afero.NewMemMapFs()
			require.NoError(t, afero.WriteFile(fs, "a.feature", []byte("Feature: x\n  Scenario: y\n    Then "+tt.step+"\n"), 0o600))
			src := language.Source{Path: "a.feature", Rel: "a.feature"}
			discovery := &orchestratormock.MockBasedDiscovery{}
			discovery.On("Discover", mock.Anything, []string{"a.feature"}).Return([]orchestrator.Unit{{Path: "a.feature", Sources: []language.Source{src}}}, nil).Once()
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fx.New(validateGraph(tt.cfg, fs, discovery), NewValidateFxOptions(), fx.Populate(&uc))
			require.NoError(t, app.Start(t.Context()))
			t.Cleanup(func() { assert.NoError(t, app.Stop(context.WithoutCancel(t.Context()))) })

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Paths: []string{"a.feature"}})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Units, 1)
			require.Len(t, got.Units[0].Features, 1)
			if tt.wantErr == "" {
				assert.NoError(t, got.Units[0].Features[0].Err)
				return
			}
			assert.ErrorContains(t, got.Units[0].Features[0].Err, tt.wantErr)
		})
	}
}

func TestNewVocabularyFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[VocabularyRequest, *VocabularyResult]
	app := fx.New(
		fx.NopLogger,
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider(), fx.As(new(trace.TracerProvider)))),
		fx.Supply(build, argo, zap.NewNop()),
		fx.Provide(func() telemetry.Relay { return nil }),
		NewVocabularyFxOptions(),
		fx.Populate(&uc),
	)
	require.NoError(t, app.Start(t.Context()))
	t.Cleanup(func() { assert.NoError(t, app.Stop(context.WithoutCancel(t.Context()))) })

	// Act
	got, err := uc.Execute(t.Context(), VocabularyRequest{})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, VocabularyMetadata{CLI: VocabularyCLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "github", Engine: "argo"}, got.Metadata)
}
