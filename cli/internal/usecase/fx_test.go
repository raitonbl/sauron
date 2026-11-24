package usecase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
	servicemock "github.com/delfimarime/sauron/cli/internal/service/mock"
)

func TestNewRunFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[RunRequest, *RunResult]

	// Act
	fxtest.New(t, baseGraph(config.Configuration{}, runServices()), NewRunFxOptions(), fx.Populate(&uc))

	// Assert
	assert.NotNil(t, uc)
}

// runServices is what the run use case needs beyond the base graph.
func runServices() fx.Option {
	return fx.Provide(func() service.ExecutionService { return &servicemock.MockBasedExecutionService{} })
}

// TestNewRunFxOptionsConfiguresThePlugins checks run sends each plugin its settings when
// the application starts: the test plugin refuses the setting `refuse`, and run fails before a scenario.
func TestNewRunFxOptionsConfiguresThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name     string
		settings map[string]any
		wantMsg  string
	}{
		{name: "settings the plugin takes"},
		{name: "settings the plugin refuses", settings: map[string]any{refuse: "refused"}, wantMsg: `plugin "p": refused`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Plugins: map[string]config.Plugin{"p": {File: self, Settings: tt.settings}}}
			var uc UseCase[RunRequest, *RunResult]
			app := fxtest.New(t, baseGraph(cfg, runServices()), NewRunFxOptions(), fx.Populate(&uc))

			// Act
			err := app.Start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.NoError(t, app.Stop(t.Context()))
		})
	}
}

// validateServices is what the validate use case needs beyond the base graph.
func validateServices(discovery service.DiscoveryService) fx.Option {
	return fx.Options(
		fx.Provide(func() service.DiscoveryService { return discovery }),
		fx.Supply(fx.Annotate(tracenoop.NewTracerProvider().Tracer(""), fx.As(new(trace.Tracer)))),
		fx.Provide(service.NewParser),
	)
}

func TestNewValidateFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[ValidateRequest, *ValidateResult]

	// Act
	fxtest.New(t, baseGraph(config.Configuration{}, validateServices(&servicemock.MockBasedDiscoveryService{})), NewValidateFxOptions(), fx.Populate(&uc))

	// Assert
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
		wantMsg string
	}{
		{name: "the configuration defines the plugin's custom type", types: map[string]config.Type{"environment": {Type: config.TypeString}}},
		{name: "the configuration does not define it", wantMsg: `plugin "deployer": sentence "deploy to \"{environment}\"": runtime: "deploy to \"{environment}\"": {environment} is not a type the configuration defines`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Plugins: map[string]config.Plugin{"deployer": {File: self, Settings: map[string]any{refuse: errConfigured.Error()}}}, Types: tt.types}
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fxtest.New(t, baseGraph(cfg, validateServices(&servicemock.MockBasedDiscoveryService{})), NewValidateFxOptions(), fx.Populate(&uc))

			// Act
			err := app.Start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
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
		wantMsg string
	}{
		{name: "a value the type takes", step: `deploy to "prod"`},
		{name: "a value the type refuses", step: `deploy to "Prod"`, wantMsg: `validate: line 2: scenario "y": "deploy to \"Prod\"": {environment} "Prod": does not match ^[a-z]+$`},
		{name: "a dynamic value is known only when the step runs", step: `deploy to "{{ .Values.env }}"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": "Feature: x\n  Scenario: y\n    Then " + tt.step + "\n"})
			src := service.Source{Path: filepath.Join(dir, "a.feature")}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "a.feature").Return([]service.Source{src}, nil).Once()
			cfg := config.Configuration{
				Plugins: map[string]config.Plugin{"deployer": {File: self, Settings: map[string]any{refuse: errConfigured.Error()}}},
				Types:   map[string]config.Type{"environment": {Type: config.TypeString, Pattern: "^[a-z]+$"}},
			}
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fxtest.New(t, baseGraph(cfg, validateServices(discovery)), NewValidateFxOptions(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Features, 1)
			if tt.wantMsg == "" {
				assert.NoError(t, got.Features[0].Err)
				return
			}
			assert.EqualError(t, got.Features[0].Err, tt.wantMsg)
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
		wantMsg string
	}{
		{name: "a status it takes", step: "the workflow status should be SUCCEEDED"},
		{name: "a status it refuses", step: "the workflow status should be DONE", wantMsg: `validate: line 2: scenario "y": "the workflow status should be DONE": {status} "DONE": service: unknown status: "DONE"`},
		{name: "a Git-only step on the repository's own CI", step: "a workflow should be triggered"},
		{name: "a Git-only step on another engine", cfg: argo, step: "a workflow should be triggered", wantMsg: `validate: line 2: scenario "y": "a workflow should be triggered": integration: `},
		{name: "a step no sentence matches", step: "anything at all"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": "Feature: x\n  Scenario: y\n    Then " + tt.step + "\n"})
			src := service.Source{Path: filepath.Join(dir, "a.feature")}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "a.feature").Return([]service.Source{src}, nil).Once()
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fxtest.New(t, baseGraph(tt.cfg, validateServices(discovery)), NewValidateFxOptions(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Features, 1)
			if tt.wantMsg == "" {
				assert.NoError(t, got.Features[0].Err)
				return
			}
			assert.ErrorContains(t, got.Features[0].Err, tt.wantMsg)
		})
	}
}

func TestNewVocabularyFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[VocabularyRequest, *VocabularyResult]
	app := fxtest.New(t, baseGraph(argo, fx.Supply(build)), NewVocabularyFxOptions(), fx.Populate(&uc))
	app.RequireStart()
	t.Cleanup(app.RequireStop)

	// Act
	got, err := uc.Execute(t.Context(), VocabularyRequest{})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, VocabularyMetadata{CLI: VocabularyCLI{Version: "1.0.0", Hash: "0123abc"}, Repository: "github", Engine: "argo"}, got.Metadata)
}
