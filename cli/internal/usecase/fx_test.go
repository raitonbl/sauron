package usecase

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
)

// repository is what run needs to build its providers.
var repository = config.Repository{Kind: config.KindGitHub, Token: "t"}

func TestNewRunFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[RunRequest, *RunResult]

	// Act
	fxtest.New(t, baseGraph(config.Configuration{Repository: repository}, fx.Supply(build)), NewRunFxOptions(), runServices(), fx.Populate(&uc))

	// Assert
	assert.NotNil(t, uc)
}

// TestNewRunFxOptionsConfiguresThePlugins checks run checks each plugin's settings against
// its schema, then sends it the resolved settings when the application starts: the test
// plugin refuses the setting `refuse`, and run fails before a scenario.
func TestNewRunFxOptionsConfiguresThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name        string
		settings    map[string]any
		environment map[string]string
		wantMasked  []string
		wantMsg     string
	}{
		{name: "no settings"},
		{
			name:        "settings the plugin takes, text parsed and a secret from the environment masked",
			settings:    map[string]any{"retries": "3", "verbose": true, "hosts": []any{"a"}, "auth": map[string]any{"url": "https://vault.local"}},
			environment: map[string]string{"SAURON_PLUGIN_P_AUTH_TOKEN": "s3cret-token"},
			wantMasked:  []string{"s3cret-token"},
		},
		{name: "settings the plugin refuses", settings: map[string]any{refuse: "refused"}, wantMsg: `plugin "p": refused`},
		{
			name:        "a value from the environment reaches the plugin",
			environment: map[string]string{"SAURON_PLUGIN_P_REFUSE": "from the environment"},
			wantMsg:     `plugin "p": from the environment`,
		},
		{name: "a setting its schema refuses", settings: map[string]any{"retries": "many"}, wantMsg: `plugin "p": settings: retries: expected a number, got a string`},
		{
			name:     "a required sensitive setting run has not got",
			settings: map[string]any{"auth": map[string]any{"url": "https://vault.local"}},
			wantMsg:  `plugin "p": settings: auth.token: is required`,
		},
		{
			name:       "a sensitive setting in the configuration, refused and masked",
			settings:   map[string]any{"auth": map[string]any{"url": "https://vault.local", "token": "s3cret-token"}},
			wantMasked: []string{"s3cret-token"},
			wantMsg:    `plugin "p": settings: auth.token: is sensitive: set SAURON_PLUGIN_P_AUTH_TOKEN`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{
				Repository:        repository,
				EnvPrefix:         "SAURON",
				Plugins:           map[string]config.Plugin{"p": {File: self, Settings: tt.settings}},
				PluginEnvironment: tt.environment,
				Types:             map[string]config.Type{"environment": {Type: config.TypeString}},
			}
			var (
				uc   UseCase[RunRequest, *RunResult]
				mask *config.SecretMask
			)
			app := fxtest.New(t, baseGraph(cfg, fx.Supply(build)), NewRunFxOptions(), runServices(), fx.Populate(&uc, &mask))

			// Act
			err := app.Start(t.Context())

			// Assert
			for _, secret := range tt.wantMasked {
				assert.Equal(t, "***", mask.Mask(secret))
			}
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.NoError(t, app.Stop(t.Context()))
		})
	}
}

// TestNewRunFxOptionsGroupErrorMessage runs the real discovery and execution on files:
// run fails with the first group error in path order, only once every file is read.
func TestNewRunFxOptionsGroupErrorMessage(t *testing.T) {
	conflict := "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: s\n    Given a\n"
	plain := "Feature: y\n  Scenario: u\n    Given a\n"
	tests := []struct {
		name  string
		files map[string]string
		// wantMsg is formatted with the collection's path.
		wantMsg string
	}{
		{
			name:    "two scenarios in two groups report the first",
			files:   map[string]string{"a.feature": conflict + "  @sauron_group_c\n  Scenario: t\n    Given a\n", "b.feature": plain},
			wantMsg: "run: execution: group: scenario is in two groups: %s/a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name:    "two files in two groups report the first path",
			files:   map[string]string{"a.feature": plain, "b.feature": conflict, "c.feature": strings.Replace(conflict, "group_b", "group_c", 1)},
			wantMsg: "run: execution: group: scenario is in two groups: %s/b.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name:    "an invalid group name",
			files:   map[string]string{"a.feature": "Feature: x\n  @sauron_group_deploy,prod\n  Scenario: s\n    Given a\n"},
			wantMsg: "run: execution: group: invalid name: %s/a.feature:3: @sauron_group_deploy,prod: no ',', '~' or '&&'",
		},
		{
			name:  "a later file that cannot be parsed fails first",
			files: map[string]string{"a.feature": conflict, "b.feature": plain + "    Feature: z\n"},
			wantMsg: "run: execution: parser: %s/b.feature: (4:5): expected: #EOF, #TableRow, #DocStringSeparator, #StepLine, " +
				"#TagLine, #ExamplesLine, #ScenarioLine, #RuleLine, #Comment, #Empty, got '    Feature: z'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			files := make(map[string]string, len(tt.files))
			for name, content := range tt.files {
				files["smoke/"+name] = content
			}
			collection := filepath.Join(writeFiles(t, files), "smoke")
			var uc UseCase[RunRequest, *RunResult]
			fxtest.New(t, baseGraph(config.Configuration{Repository: repository}, fx.Supply(build)), NewRunFxOptions(), runServices(), fx.Populate(&uc))

			// Act
			got, err := uc.Execute(t.Context(), RunRequest{Path: collection})

			// Assert
			assert.Nil(t, got)
			assert.EqualError(t, err, fmt.Sprintf(tt.wantMsg, collection))
		})
	}
}

// withDiscovery puts discovery in place of the graph's discovery service.
func withDiscovery(discovery service.DiscoveryService) fx.Option {
	return fx.Decorate(func(service.DiscoveryService) service.DiscoveryService { return discovery })
}

func TestNewValidateFxOptions(t *testing.T) {
	// Arrange
	var uc UseCase[ValidateRequest, *ValidateResult]

	// Act
	fxtest.New(t, baseGraph(config.Configuration{}, withDiscovery(&servicemock.MockBasedDiscoveryService{})), NewValidateFxOptions(), validateServices(), fx.Populate(&uc))

	// Assert
	assert.NotNil(t, uc)
}

// TestNewValidateFxOptionsStartsThePlugins checks validate starts the plugins, so their
// sentences are resolved against the configuration's custom types, and checks their
// settings, without credentials and without configuring them.
func TestNewValidateFxOptionsStartsThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	environment := map[string]config.Type{"environment": {Type: config.TypeString}}
	tests := []struct {
		name        string
		types       map[string]config.Type
		settings    map[string]any
		environment map[string]string
		wantMsg     string
	}{
		{name: "the configuration defines the plugin's custom type", types: environment},
		{name: "the configuration does not define it", wantMsg: `plugin "deployer": sentence "deploy to \"{environment}\"": runtime: "deploy to \"{environment}\"": {environment} is not a type the configuration defines`},
		{
			name:     "a required sensitive setting may be absent: validate has no credentials",
			types:    environment,
			settings: map[string]any{"auth": map[string]any{"url": "https://vault.local"}},
		},
		{
			name:     "a setting its schema does not declare",
			types:    environment,
			settings: map[string]any{"tokn": "x"},
			wantMsg:  `plugin "deployer": settings: tokn: unknown attribute`,
		},
		{
			name:        "a variable that names no setting",
			types:       environment,
			environment: map[string]string{"SAURON_PLUGIN_GONE_TOKEN": "s3cret-stale"},
			wantMsg:     "SAURON_PLUGIN_GONE_TOKEN: names no setting of a configured plugin",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			settings := map[string]any{refuse: errConfigured.Error()}
			maps.Copy(settings, tt.settings)
			cfg := config.Configuration{
				EnvPrefix:         "SAURON",
				Plugins:           map[string]config.Plugin{"deployer": {File: self, Settings: settings}},
				PluginEnvironment: tt.environment,
				Types:             tt.types,
			}
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fxtest.New(t, baseGraph(cfg, withDiscovery(&servicemock.MockBasedDiscoveryService{})), NewValidateFxOptions(), validateServices(), fx.Populate(&uc))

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

// TestNewValidateFxOptionsDescribesThePlugins checks the graph describes the started test
// plugin by its alias and reported metadata, with its settings in effect and no sensitive value.
func TestNewValidateFxOptionsDescribesThePlugins(t *testing.T) {
	// Arrange
	self, err := os.Executable()
	require.NoError(t, err)
	cfg := config.Configuration{
		EnvPrefix:         "SAURON",
		Plugins:           map[string]config.Plugin{"p": {File: self, Settings: map[string]any{"auth": map[string]any{"url": "https://vault.local"}, "retries": "3"}}},
		PluginEnvironment: map[string]string{"SAURON_PLUGIN_P_AUTH_TOKEN": "s3cret-token"},
		Types:             map[string]config.Type{"environment": {Type: config.TypeString}},
	}
	var descriptors plugin.Descriptors
	app := fxtest.New(t, baseGraph(cfg, withDiscovery(&servicemock.MockBasedDiscoveryService{})), NewValidateFxOptions(), validateServices(), fx.Populate(&descriptors))
	require.NoError(t, app.Start(t.Context()))

	// Act
	got := descriptors()
	stopErr := app.Stop(t.Context())

	// Assert
	require.NoError(t, stopErr)
	assert.Equal(t, []plugin.Descriptor{{
		Alias: "p", Name: deployerName, Description: deployerDescription, Version: deployerVersion,
		Settings: []plugin.Setting{
			{Key: "auth.token", Sensitive: true},
			{Key: "auth.url", Value: "https://vault.local"},
			{Key: "retries", Value: float64(3)},
		},
	}}, got)
	assert.NotContains(t, fmt.Sprintf("%#v", got), "s3cret-token")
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
		{name: "a value the type refuses", step: `deploy to "Prod"`, wantMsg: `{environment} "Prod": does not match ^[a-z]+$`},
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
			app := fxtest.New(t, baseGraph(cfg, withDiscovery(discovery)), NewValidateFxOptions(), validateServices(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 1)
			if tt.wantMsg == "" {
				assert.Empty(t, got.Feature[0].Problem)
				return
			}
			assert.Equal(t, []ValidateProblem{{Type: ProblemInvalidValue, Line: 3, Reason: tt.wantMsg}}, got.Feature[0].Problem)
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
		name string
		cfg  config.Configuration
		step string
		want ValidateProblem
	}{
		{name: "a status it takes", step: "the workflow status should be SUCCEEDED"},
		{name: "a status it refuses", step: "the workflow status should be DONE", want: ValidateProblem{Type: ProblemInvalidValue, Line: 3, Reason: `{status} "DONE": service: unknown status: "DONE"`}},
		{name: "a Git-only step on the repository's own CI", step: "a workflow should be triggered"},
		{name: "a Git-only step on another engine", cfg: argo, step: "a workflow should be triggered", want: ValidateProblem{Type: ProblemUnsupportedStep, Line: 3, Reason: integration.ErrNotGitEngine.Error()}},
		{name: "a start on the merge request with no repository named", step: "the workflow is started on the merge request"},
		{name: "a start on the merge request on GitHub's own CI", cfg: github, step: "the workflow is started on the merge request", want: ValidateProblem{Type: ProblemUnsupportedStep, Line: 3, Reason: integration.ErrNoMergeRequestStart.Error()}},
		{name: "a step no sentence matches", step: "anything at all", want: ValidateProblem{Type: ProblemUndefinedStep, Line: 3, Reason: `no sentence matches "anything at all"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": "Feature: x\n  Scenario: y\n    Then " + tt.step + "\n"})
			src := service.Source{Path: filepath.Join(dir, "a.feature")}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "a.feature").Return([]service.Source{src}, nil).Once()
			var uc UseCase[ValidateRequest, *ValidateResult]
			app := fxtest.New(t, baseGraph(tt.cfg, withDiscovery(discovery)), NewValidateFxOptions(), validateServices(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 1)
			if tt.want == (ValidateProblem{}) {
				assert.Empty(t, got.Feature[0].Problem)
				return
			}
			assert.Equal(t, []ValidateProblem{tt.want}, got.Feature[0].Problem)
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

// TestNewVocabularyFxOptionsStartsThePlugins checks vocabulary reads the plugins'
// sentences before any settings: it neither checks nor sends them, so a setting the
// plugin refuses, one its schema does not declare and a variable that names no setting
// all leave the plugin's sentence in the vocabulary.
func TestNewVocabularyFxOptionsStartsThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name        string
		settings    map[string]any
		environment map[string]string
	}{
		{name: "a setting the plugin refuses at Configure", settings: map[string]any{refuse: errConfigured.Error()}},
		{
			name:        "a setting its schema does not declare, with a variable that names no setting",
			settings:    map[string]any{"tokn": "x"},
			environment: map[string]string{"SAURON_PLUGIN_GONE_TOKEN": "s3cret-stale"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := argo
			cfg.EnvPrefix = "SAURON"
			cfg.Plugins = map[string]config.Plugin{"deployer": {File: self, Settings: tt.settings}}
			cfg.PluginEnvironment = tt.environment
			cfg.Types = map[string]config.Type{"environment": {Type: config.TypeString}}
			var uc UseCase[VocabularyRequest, *VocabularyResult]
			app := fxtest.New(t, baseGraph(cfg, fx.Supply(build)), NewVocabularyFxOptions(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), VocabularyRequest{})

			// Assert
			require.NoError(t, err)
			var sentences []string
			for _, s := range got.Spec.Sentences {
				if s.Source == "deployer" {
					sentences = append(sentences, s.Text)
				}
			}
			assert.Equal(t, []string{`deploy to "{environment}"`}, sentences)
		})
	}
}

func TestNewVocabularyFxOptionsBuildsNoExporter(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
	}{
		{name: "the exporter vocabulary does not build", exporter: "console"},
		{name: "a value Sauron ignores", exporter: "carrier-pigeon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("OTEL_TRACES_EXPORTER", tt.exporter)
			var graph struct {
				fx.In
				UseCase  UseCase[VocabularyRequest, *VocabularyResult]
				Provider trace.TracerProvider
			}
			app := fx.New(
				fx.Supply(build, config.Configuration{Log: config.Log{Level: "error"}}, new(config.SecretMask), &http.Client{}),
				pools(),
				telemetry.NewFxOptions(),
				NewVocabularyFxOptions(),
				fx.Populate(&graph),
			)

			// Act
			err := app.Start(t.Context())

			// Assert
			require.NoError(t, err)
			assert.NotNil(t, graph.UseCase)
			_, isSDK := graph.Provider.(*sdktrace.TracerProvider)
			assert.False(t, isSDK, "vocabulary traces nothing")
			require.NoError(t, app.Stop(t.Context()))
		})
	}
}

func TestNewValidateFxOptionsBuildsNoExporter(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
	}{
		{name: "the exporter validate does not build", exporter: "console"},
		{name: "a value Sauron ignores", exporter: "carrier-pigeon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("OTEL_TRACES_EXPORTER", tt.exporter)
			var graph struct {
				fx.In
				UseCase  UseCase[ValidateRequest, *ValidateResult]
				Provider trace.TracerProvider
			}
			app := fx.New(
				fx.Supply(build, config.Configuration{Log: config.Log{Level: "error"}}, new(config.SecretMask), &http.Client{}),
				pools(),
				telemetry.NewFxOptions(),
				withDiscovery(&servicemock.MockBasedDiscoveryService{}),
				NewValidateFxOptions(),
				validateServices(),
				fx.Populate(&graph),
			)

			// Act
			err := app.Start(t.Context())

			// Assert
			require.NoError(t, err)
			assert.NotNil(t, graph.UseCase)
			_, isSDK := graph.Provider.(*sdktrace.TracerProvider)
			assert.False(t, isSDK, "validate traces nothing")
			require.NoError(t, app.Stop(t.Context()))
		})
	}
}

// TestNewServerFxOptions checks the server's graph launches the plugins with their settings checked
// and never configured, and that the registry and the use cases share one bus.
func TestNewServerFxOptions(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name     string
		settings map[string]any
		wantMsg  string
	}{
		{name: "a setting the plugin would refuse if it were configured", settings: map[string]any{refuse: errConfigured.Error()}},
		{name: "a setting its schema refuses", settings: map[string]any{refuse: errConfigured.Error(), "retries": "many"}, wantMsg: `plugin "p": settings: retries: expected a number, got a string`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{
				EnvPrefix: "SAURON",
				Plugins:   map[string]config.Plugin{"p": {File: self, Settings: tt.settings}},
				Types:     map[string]config.Type{"environment": {Type: config.TypeString, Pattern: "^[a-z]+$"}},
			}
			dir := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: y\n    Then deploy to \"prod\"\n"})
			launcher := ExecutionLauncher(func(context.Context, config.Configuration, RunRequest) (*RunResult, error) { return nil, errBoom })
			var graph struct {
				fx.In
				Info          UseCase[GetInfoRequest, *GetInfoResult]
				Configuration UseCase[GetConfigurationRequest, *GetConfigurationResult]
				Plugins       UseCase[ListPluginsRequest, *ListPluginsResult]
				Create        UseCase[CreateExecutionRequest, *CreateExecutionResult]
				List          UseCase[ListExecutionsRequest, *ListExecutionsResult]
				Get           UseCase[GetExecutionRequest, *GetExecutionResult]
				Cancel        UseCase[CancelExecutionRequest, *CancelExecutionResult]
				Delete        UseCase[DeleteExecutionRequest, *DeleteExecutionResult]
				Features      UseCase[ListFeaturesRequest, *ListFeaturesResult]
				Scenarios     UseCase[ListScenariosRequest, *ListScenariosResult]
				Scenario      UseCase[GetScenarioRequest, *GetScenarioResult]
				Log           UseCase[ReadScenarioLogRequest, *ReadScenarioLogResult]
				Trace         UseCase[ReadScenarioTraceRequest, *ReadScenarioTraceResult]
				Subscribe     UseCase[SubscribeEventsRequest, *SubscribeEventsResult]
				Validate      UseCase[ValidateRequest, *ValidateResult]
				Vocabulary    UseCase[VocabularyRequest, *VocabularyResult]
				Stop          StopExecutions
				Registry      *executionRegistry
				Events        *event.Bus[service.APIEvent]
			}
			app := fxtest.New(t, baseGraph(cfg, fx.Supply(build, launcher)), NewServerFxOptions(), validateServices(), fx.Populate(&graph))

			// Act
			err := app.Start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			t.Cleanup(app.RequireStop)
			assert.Same(t, graph.Events, graph.Registry.events)
			plugins, err := graph.Plugins.Execute(t.Context(), ListPluginsRequest{})
			require.NoError(t, err)
			require.Len(t, plugins.Items, 1)
			assert.Equal(t, "p", plugins.Items[0].ID)

			sub, err := graph.Subscribe.Execute(t.Context(), SubscribeEventsRequest{})
			require.NoError(t, err)
			req := CreateExecutionRequest{Name: "Release check", Path: filepath.Join(dir, "smoke"), ReportDirectory: filepath.Join(dir, "out")}
			created, err := graph.Create.Execute(t.Context(), req)
			require.NoError(t, err)
			select {
			case ev := <-sub.Events:
				assert.Equal(t, EventTypeExecutionCreate, ev.Type)
				assert.Contains(t, string(ev.Data), created.ID)
			case <-time.After(5 * time.Second):
				t.Fatal("the subscriber got no event")
			}

			require.NoError(t, graph.Stop(t.Context()))
			req.Name = "Another"
			_, err = graph.Create.Execute(t.Context(), req)
			var e *Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, CodeShuttingDown, e.Code)
		})
	}
}
