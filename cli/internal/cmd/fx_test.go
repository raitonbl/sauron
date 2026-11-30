package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/integration"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/service/mock"
	"github.com/raitonbl/sauron/cli/internal/usecase"
)

type (
	runUseCase        = usecase.UseCase[usecase.RunRequest, usecase.RunResult]
	validateUseCase   = usecase.UseCase[usecase.ValidateRequest, *usecase.ValidateResult]
	vocabularyUseCase = usecase.UseCase[usecase.GetVocabularyRequest, *usecase.GetVocabularyResult]
)

func TestGraphs(t *testing.T) {
	groups := new(process.Groups)
	execution := runnerOf(newServerPools(t), zapcore.AddSync(io.Discard), config.Configuration{Repository: repository})
	execution.groups = groups
	cfg := config.Configuration{Repository: repository}
	untraced := baseGraph(cfg, fx.Supply(build))
	traced := tracedBaseGraph(cfg, fx.Supply(build))
	needsTracing := func(t assert.TestingT, err error, msgAndArgs ...any) bool {
		return assert.ErrorContains(t, err, "missing type: *telemetry.TraceFileRouter", msgAndArgs...)
	}
	tests := []struct {
		name   string
		base   fx.Option
		graph  func(*process.Groups) fx.Option
		target func() any
		// assertUntraced checks the graph on the base without tracing: only a graph that runs scenarios needs the
		// tracing it is executed with.
		assertUntraced assert.ErrorAssertionFunc
		wantGroups     bool
	}{
		{name: "run", base: traced, graph: runGraph, target: func() any { return new(runDeps) }, assertUntraced: needsTracing, wantGroups: true},
		{name: "scenario", base: traced, graph: scenarioGraph, target: func() any { return new(service.Runner) }, assertUntraced: needsTracing, wantGroups: true},
		{name: "validate", base: untraced, graph: func(*process.Groups) fx.Option { return validateGraph() }, target: func() any { return new(validateUseCase) }, assertUntraced: assert.NoError},
		{name: "vocabulary", base: untraced, graph: func(*process.Groups) fx.Option { return vocabularyGraph() }, target: func() any { return new(vocabularyUseCase) }, assertUntraced: assert.NoError},
		{name: "server", base: untraced, graph: serverGraph, target: func() any { return new(serveDeps) }, assertUntraced: assert.NoError, wantGroups: true},
		{name: "execution", base: traced, graph: func(*process.Groups) fx.Option { return execution.graph("X") }, target: func() any { return new(service.Runner) }, assertUntraced: needsTracing, wantGroups: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got struct {
				fx.In
				Encode service.EventEncoder
				Groups *process.Groups `optional:"true"`
			}

			// Act
			validateErr := fx.ValidateApp(tt.base, tt.graph(groups), fx.Populate(tt.target()))
			buildErr := fx.New(fx.NopLogger, tt.base, tt.graph(groups), fx.Populate(&got)).Err()
			untracedErr := fx.ValidateApp(untraced, tt.graph(groups), fx.Populate(tt.target()))

			// Assert
			require.NoError(t, validateErr)
			require.NoError(t, buildErr)
			tt.assertUntraced(t, untracedErr)
			assert.NotNil(t, got.Encode)
			assert.Equal(t, tt.wantGroups, got.Groups == groups, "the process's groups")
		})
	}
}

// TestCommandsTracing pins which commands are executed with tracing: run only, of those that take graph options; each
// execution is pinned by TestExecutionRunnerTraces. The probe runs as the graph is built, so the command's own outcome,
// on a cancelled ctx, does not matter.
func TestCommandsTracing(t *testing.T) {
	cfg := config.Configuration{Repository: repository, Log: config.Log{Level: "error"}}
	tests := []struct {
		name       string
		execute    func(ctx context.Context, probe fx.Option) error
		wantRouter bool
	}{
		{
			name: "run",
			execute: func(ctx context.Context, probe fx.Option) error {
				return run(ctx, io.Discard, io.Discard, build, cfg, usecase.RunRequest{}, time.Second, nil, probe)
			},
			wantRouter: true,
		},
		{
			name: "serve",
			execute: func(ctx context.Context, probe fx.Option) error {
				return serve(ctx, io.Discard, build, cfg, nil, probe)
			},
		},
		{
			name: "validate",
			execute: func(ctx context.Context, probe fx.Option) error {
				return validate(ctx, io.Discard, build, cfg, usecase.ValidateRequest{}, probe)
			},
		},
		{
			name: "show vocabulary",
			execute: func(ctx context.Context, probe fx.Option) error {
				return vocabulary(ctx, io.Discard, build, cfg, "json", probe)
			},
		},
		{
			name: "export vocabulary",
			execute: func(ctx context.Context, probe fx.Option) error {
				return exportVocabulary(ctx, io.Discard, build, cfg, "json", "", probe)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			var (
				probed bool
				router *telemetry.TraceFileRouter
			)
			probe := fx.Invoke(func(in struct {
				fx.In
				Router *telemetry.TraceFileRouter `optional:"true"`
			}) {
				probed, router = true, in.Router
			})

			// Act
			_ = tt.execute(ctx, probe)

			// Assert
			require.True(t, probed, "the command's graph is built")
			assert.Equal(t, tt.wantRouter, router != nil)
		})
	}
}

func TestScenarioGraph(t *testing.T) {
	// Arrange
	var (
		runner  service.Runner
		plugins service.PluginService
	)

	// Act
	app := fxtest.New(t, tracedBaseGraph(config.Configuration{Repository: repository}, fx.Supply(build)), scenarioGraph(new(process.Groups)), fx.Populate(&runner, &plugins))
	app.RequireStart()
	t.Cleanup(app.RequireStop)

	// Assert
	assert.NotNil(t, runner)
	assert.NotNil(t, plugins)
}

// TestRunGraphConfiguresThePlugins checks run checks each plugin's settings against
// its schema, then sends it the resolved settings when the application starts: the test
// plugin refuses the setting `refuse`, and run fails before a scenario.
func TestRunGraphConfiguresThePlugins(t *testing.T) {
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
				uc   runUseCase
				mask *config.SecretMask
			)
			app := fxtest.New(t, tracedBaseGraph(cfg, fx.Supply(build)), runGraph(new(process.Groups)), fx.Populate(&uc, &mask))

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

// TestRunGraphGroupErrorMessage runs the real discovery and execution on files:
// run fails with the first group error in path order, only once every file is read.
func TestRunGraphGroupErrorMessage(t *testing.T) {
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
			var uc runUseCase
			fxtest.New(t, tracedBaseGraph(config.Configuration{Repository: repository}, fx.Supply(build)), runGraph(new(process.Groups)), fx.Populate(&uc))

			// Act
			got, err := uc.Execute(t.Context(), usecase.RunRequest{Path: collection, ReportDirectory: filepath.Join(t.TempDir(), "report")})

			// Assert
			assert.Equal(t, usecase.RunResult{State: service.StateErrored}, got)
			assert.EqualError(t, err, fmt.Sprintf(tt.wantMsg, collection))
		})
	}
}

// withDiscovery puts discovery in place of the graph's discovery service.
func withDiscovery(discovery service.DiscoveryService) fx.Option {
	return fx.Decorate(func(service.DiscoveryService) service.DiscoveryService { return discovery })
}

// TestValidateGraphStartsThePlugins checks validate starts the plugins, so their
// sentences are resolved against the configuration's custom types, and checks their
// settings, without credentials and without configuring them.
func TestValidateGraphStartsThePlugins(t *testing.T) {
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
			var uc validateUseCase
			app := fxtest.New(t, baseGraph(cfg, withDiscovery(&servicemock.MockBasedDiscoveryService{})), validateGraph(), fx.Populate(&uc))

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

// TestValidateGraphDescribesThePlugins checks the graph describes the started test
// plugin by its alias and reported metadata, with its settings in effect and no sensitive value.
func TestValidateGraphDescribesThePlugins(t *testing.T) {
	// Arrange
	self, err := os.Executable()
	require.NoError(t, err)
	cfg := config.Configuration{
		EnvPrefix:         "SAURON",
		Plugins:           map[string]config.Plugin{"p": {File: self, Settings: map[string]any{"auth": map[string]any{"url": "https://vault.local"}, "retries": "3"}}},
		PluginEnvironment: map[string]string{"SAURON_PLUGIN_P_AUTH_TOKEN": "s3cret-token"},
		Types:             map[string]config.Type{"environment": {Type: config.TypeString}},
	}
	var plugins service.PluginService
	app := fxtest.New(t, baseGraph(cfg, withDiscovery(&servicemock.MockBasedDiscoveryService{})), validateGraph(), fx.Populate(&plugins))
	require.NoError(t, app.Start(t.Context()))

	// Act
	got := plugins.List()
	stopErr := app.Stop(t.Context())

	// Assert
	require.NoError(t, stopErr)
	assert.Equal(t, []service.Plugin{{
		Alias: "p", Name: deployerName, Description: deployerDescription, Version: deployerVersion, File: self,
		Settings: []service.PluginSetting{
			{Key: "auth.token", Sensitive: true},
			{Key: "auth.url", Value: "https://vault.local"},
			{Key: "retries", Value: float64(3)},
		},
	}}, got)
	assert.NotContains(t, fmt.Sprintf("%#v", got), "s3cret-token")
}

// TestValidateGraphChecksCustomValues runs validate end to end with the plugin started:
// a literal value its custom type refuses is reported, a dynamic value is not checked.
func TestValidateGraphChecksCustomValues(t *testing.T) {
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
			var uc validateUseCase
			app := fxtest.New(t, baseGraph(cfg, withDiscovery(discovery)), validateGraph(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), usecase.ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 1)
			if tt.wantMsg == "" {
				assert.Empty(t, got.Feature[0].Problem)
				return
			}
			assert.Equal(t, []usecase.ValidateProblem{{Type: "INVALID-VALUE", Line: 3, Reason: tt.wantMsg}}, got.Feature[0].Problem)
		})
	}
}

// TestValidateGraphChecksCoreSentences runs validate end to end on Sauron's own
// sentences: a literal value of a built-in type is checked like a custom one, and a
// Git-only sentence is reported when the engine is not the repository's own CI.
func TestValidateGraphChecksCoreSentences(t *testing.T) {
	argo := config.Configuration{
		Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "revision"}},
		EngineName: "argo",
	}
	github := config.Configuration{
		Repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.com"},
		Engines:    map[string]config.Engine{"actions": {Ref: config.RefRepository}},
		EngineName: "actions",
	}
	tests := []struct {
		name string
		cfg  config.Configuration
		step string
		want usecase.ValidateProblem
	}{
		{name: "a status it takes", step: "the workflow status should be SUCCEEDED"},
		{name: "a status it refuses", step: "the workflow status should be DONE", want: usecase.ValidateProblem{Type: "INVALID-VALUE", Line: 3, Reason: `{status} "DONE": service: unknown status: "DONE"`}},
		{name: "a Git-only step on the repository's own CI", step: "a workflow should be triggered"},
		{name: "a Git-only step on another engine", cfg: argo, step: "a workflow should be triggered", want: usecase.ValidateProblem{Type: "UNSUPPORTED-STEP", Line: 3, Reason: integration.ErrNotGitEngine.Error()}},
		{name: "a start on the merge request with no repository named", step: "the workflow is started on the merge request"},
		{name: "a start on the merge request on GitHub's own CI", cfg: github, step: "the workflow is started on the merge request", want: usecase.ValidateProblem{Type: "UNSUPPORTED-STEP", Line: 3, Reason: integration.ErrNoMergeRequestStart.Error()}},
		{name: "a step no sentence matches", step: "anything at all", want: usecase.ValidateProblem{Type: "UNDEFINED-STEP", Line: 3, Reason: `no sentence matches "anything at all"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": "Feature: x\n  Scenario: y\n    Then " + tt.step + "\n"})
			src := service.Source{Path: filepath.Join(dir, "a.feature")}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, "a.feature").Return([]service.Source{src}, nil).Once()
			var uc validateUseCase
			app := fxtest.New(t, baseGraph(tt.cfg, withDiscovery(discovery)), validateGraph(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), usecase.ValidateRequest{Path: "a.feature"})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 1)
			if tt.want == (usecase.ValidateProblem{}) {
				assert.Empty(t, got.Feature[0].Problem)
				return
			}
			assert.Equal(t, []usecase.ValidateProblem{tt.want}, got.Feature[0].Problem)
		})
	}
}

// TestVocabularyGraphStartsThePlugins checks vocabulary reads the plugins'
// sentences before any settings: it neither checks nor sends them, so a setting the
// plugin refuses, one its schema does not declare and a variable that names no setting
// all leave the plugin's sentence in the vocabulary.
func TestVocabularyGraphStartsThePlugins(t *testing.T) {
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
			cfg := config.Configuration{
				Repository:        config.Repository{Kind: config.KindGitHub, URL: "https://github.com"},
				Engines:           map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci"}},
				EngineName:        "argo",
				EnvPrefix:         "SAURON",
				Plugins:           map[string]config.Plugin{"deployer": {File: self, Settings: tt.settings}},
				PluginEnvironment: tt.environment,
				Types:             map[string]config.Type{"environment": {Type: config.TypeString}},
			}
			var uc vocabularyUseCase
			app := fxtest.New(t, baseGraph(cfg, fx.Supply(build)), vocabularyGraph(), fx.Populate(&uc))
			app.RequireStart()
			t.Cleanup(app.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), usecase.GetVocabularyRequest{})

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

func TestVocabularyGraphBuildsNoExporter(t *testing.T) {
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
				UseCase  vocabularyUseCase
				Provider trace.TracerProvider
			}
			app := fx.New(
				fx.Supply(build, config.Configuration{Log: config.Log{Level: "error"}}, new(config.SecretMask), &http.Client{}),
				pools(),
				telemetry.NewFxOption(),
				vocabularyGraph(),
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

func TestValidateGraphBuildsNoExporter(t *testing.T) {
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
				UseCase  validateUseCase
				Provider trace.TracerProvider
			}
			app := fx.New(
				fx.Supply(build, config.Configuration{Log: config.Log{Level: "error"}}, new(config.SecretMask), &http.Client{}),
				pools(),
				telemetry.NewFxOption(),
				withDiscovery(&servicemock.MockBasedDiscoveryService{}),
				validateGraph(),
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

// TestServerGraph checks the server's graph launches the plugins with their settings checked
// and never configured, and that the use cases run on its scheduler.
func TestServerGraph(t *testing.T) {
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
			var graph struct {
				fx.In
				Plugins    usecase.UseCase[usecase.ListPluginsRequest, *usecase.ListPluginsResult]
				Create     usecase.UseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]
				Executions service.ExecutionService
			}
			stub := &servicemock.MockBasedRunner{}
			stub.On("Run", mock.Anything, mock.Anything).Return(errBoom).Maybe()
			app := fxtest.New(t, baseGraph(cfg, fx.Supply(build)), serverGraph(new(process.Groups)),
				fx.Decorate(func(service.Runner) service.Runner { return stub }), fx.Populate(&graph))

			// Act
			err := app.Start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			t.Cleanup(app.RequireStop)
			assert.NotNil(t, graph.Executions)
			plugins, err := graph.Plugins.Execute(t.Context(), usecase.ListPluginsRequest{})
			require.NoError(t, err)
			require.Len(t, plugins.Items, 1)
			assert.Equal(t, "p", plugins.Items[0].ID)

			sub := graph.Executions.Subscribe("", nil)
			t.Cleanup(sub.Close)
			req := usecase.CreateExecutionRequest{Name: "Release check", Path: filepath.Join(dir, "smoke"), ReportDirectory: filepath.Join(dir, "out")}
			created, err := graph.Create.Execute(t.Context(), req)
			require.NoError(t, err)
			select {
			case ev := <-sub.C():
				assert.Equal(t, "ExecutionCreateEvent", ev.Event.Type)
				assert.Contains(t, string(ev.Event.Data), created.ID)
			case <-time.After(5 * time.Second):
				t.Fatal("the subscriber got no event")
			}

			require.NoError(t, graph.Executions.Stop(t.Context()))
			req.Name = "Another"
			_, err = graph.Create.Execute(t.Context(), req)
			var e *usecase.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, usecase.CodeShuttingDown, e.Code)
		})
	}
}

// TestServerGraphNoSecretReachesTheAPI runs one execution whose step fails with an error that
// holds the repository token and a plugin's sensitive setting: the runner's graph masks it once, and
// neither the stream nor the scenario shows a secret.
func TestServerGraphNoSecretReachesTheAPI(t *testing.T) {
	// Arrange
	self, err := os.Executable()
	require.NoError(t, err)
	secrets := []string{"s3cr3t-repository", "s3cret-token"}
	cfg := config.Configuration{
		Repository:        config.Repository{Kind: config.KindGitHub, Token: "s3cr3t-repository"},
		EnvPrefix:         "SAURON",
		Plugins:           map[string]config.Plugin{"p": {File: self, Settings: map[string]any{"auth": map[string]any{"url": "https://vault.local/s3cr3t-repository"}}}},
		PluginEnvironment: map[string]string{"SAURON_PLUGIN_P_AUTH_TOKEN": "s3cret-token"},
		Types:             map[string]config.Type{"environment": {Type: config.TypeString}},
	}
	dir := writeFiles(t, map[string]string{"smoke/a.feature": "Feature: x\n  Scenario: y\n    Then deploy to \"leak\"\n"})
	var graph struct {
		fx.In
		Create    usecase.UseCase[usecase.CreateExecutionRequest, *usecase.CreateExecutionResult]
		Subscribe usecase.UseCase[usecase.SubscribeEventsRequest, *usecase.SubscribeEventsResult]
		Scenarios usecase.UseCase[usecase.ListScenariosRequest, *usecase.ListScenariosResult]
		Scenario  usecase.UseCase[usecase.GetScenarioRequest, *usecase.GetScenarioResult]
	}
	app := fxtest.New(t, baseGraph(cfg, fx.Supply(build)), serverGraph(new(process.Groups)), fx.Populate(&graph))
	app.RequireStart()
	t.Cleanup(app.RequireStop)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	// Act
	created, err := graph.Create.Execute(ctx, usecase.CreateExecutionRequest{Name: "Release check", Path: filepath.Join(dir, "smoke"), ReportDirectory: filepath.Join(dir, "out")})
	require.NoError(t, err)
	sub, err := graph.Subscribe.Execute(ctx, usecase.SubscribeEventsRequest{LastEventID: created.EventID, ExecutionID: created.ID})
	require.NoError(t, err)
	t.Cleanup(sub.Close)
	var (
		stream strings.Builder
		final  usecase.Execution
	)
	for !final.State.Finished() {
		select {
		case ev, open := <-sub.Events:
			require.True(t, open, "the stream closed before the execution finished")
			stream.Write(ev.Data)
			if ev.Type == "ExecutionStateChangeEvent" {
				var env struct {
					Event struct {
						Execution usecase.Execution `json:"execution"`
					} `json:"event"`
				}
				require.NoError(t, json.Unmarshal(ev.Data, &env))
				final = env.Event.Execution
			}
		case <-ctx.Done():
			require.FailNow(t, "the execution did not finish")
		}
	}
	scenarios, err := graph.Scenarios.Execute(ctx, usecase.ListScenariosRequest{ExecutionID: created.ID})
	require.NoError(t, err)
	require.Len(t, scenarios.Items, 1)
	scenario, err := graph.Scenario.Execute(ctx, usecase.GetScenarioRequest{ExecutionID: created.ID, ScenarioID: scenarios.Items[0].ID})
	require.NoError(t, err)

	// Assert
	assert.Equal(t, service.StateFailed, final.State)
	require.NotEmpty(t, scenario.Step)
	stepErr := scenario.Step[0].Error
	assert.Contains(t, stepErr, "***")
	for _, secret := range secrets {
		assert.NotContains(t, stepErr, secret)
		assert.NotContains(t, stream.String(), secret)
	}
}

// TestServerGraphStopsTheRunsBeforeThePools is the server's second signal: Stop is cut short once it has
// cancelled the run, and the run then submits to the suites pool before it returns. The graph's stop must
// wait for the run before the app pool stops, or the pool refuses the run's task and the stop hangs.
func TestServerGraphStopsTheRunsBeforeThePools(t *testing.T) {
	// Arrange
	cancelled := make(chan struct{})
	var returned atomic.Bool
	newRunner := func(suitePondPool pond.Pool) service.Runner {
		m := &servicemock.MockBasedRunner{}
		m.On("Run", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			<-args.Get(0).(context.Context).Done()
			close(cancelled)
			time.Sleep(100 * time.Millisecond)
			_ = suitePondPool.SubmitErr(func() error { return nil }).Wait()
			args.Get(1).(service.RunPlan).Events.Close()
			returned.Store(true)
		}).Return(context.Canceled).Once()
		return m
	}
	var executions service.ExecutionService
	app := fxtest.New(t, baseGraph(config.Configuration{Repository: repository}, fx.Supply(build)), serverGraph(new(process.Groups)),
		fx.Decorate(func(in struct {
			fx.In
			Runner        service.Runner
			SuitePondPool pond.Pool `name:"suitePondPool"`
		}) service.Runner {
			return newRunner(in.SuitePondPool)
		}),
		fx.Populate(&executions),
	)
	app.RequireStart()
	root := t.TempDir()
	created, err := executions.Schedule(t.Context(), service.ExecutionSpec{
		Name: "Release check", Path: filepath.Join(root, "features"), ReportDirectory: filepath.Join(root, "report"), MaximumConcurrency: 1,
	})
	require.NoError(t, err)
	stopCtx, cancelStop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- executions.Stop(stopCtx) }()
	<-cancelled
	cancelStop()
	stopErr := <-stopped
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	// Act
	err = app.Stop(ctx)

	// Assert
	require.EqualError(t, stopErr, "wait for execution "+created.ID+": context canceled")
	require.NoError(t, err)
	assert.True(t, returned.Load(), "the graph's stop returned before the cancelled run")
	got, err := executions.Get(created.ID)
	require.NoError(t, err)
	assert.Equal(t, service.StateCancelled, got.State)
}

// stopOrder records the function name of every stop hook fx runs, in order.
type stopOrder struct{ names []string }

func (o *stopOrder) LogEvent(e fxevent.Event) {
	if stop, ok := e.(*fxevent.OnStopExecuting); ok {
		o.names = append(o.names, stop.FunctionName)
	}
}

func (o *stopOrder) index(t *testing.T, part string) int {
	t.Helper()
	i := slices.IndexFunc(o.names, func(name string) bool { return strings.Contains(name, part) })
	require.NotEqual(t, -1, i, "no stop hook %q in %v", part, o.names)
	return i
}

// TestServerGraphStopsThePluginsBeforeWaitingForTheRuns pins the server's stop order: its plugin processes are closed before
// the scheduler waits for the cancelled runs, so a run that outlasts the stop deadline cannot keep them alive.
func TestServerGraphStopsThePluginsBeforeWaitingForTheRuns(t *testing.T) {
	// Arrange
	order := &stopOrder{}
	app := fxtest.New(t, fx.WithLogger(func() fxevent.Logger { return order }),
		baseGraph(config.Configuration{Repository: repository}, fx.Supply(build)), serverGraph(new(process.Groups)),
		fx.Invoke(func(serveDeps) {}))
	app.RequireStart()

	// Act
	app.RequireStop()

	// Assert
	assert.Less(t, order.index(t, "grpcRegistry).stop"), order.index(t, "scheduler).Stop"))
}
