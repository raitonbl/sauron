package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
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

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/plugin"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/service/mock"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

type (
	runUseCase        = appusecase.UseCase[executionusecase.RunRequest, executionusecase.RunResult]
	validateUseCase   = appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]
	vocabularyUseCase = appusecase.UseCase[executionusecase.GetVocabularyRequest, *executionusecase.GetVocabularyResult]
)

func TestGraphs(t *testing.T) {
	groups := new(procgroup.Registry)
	execution := runnerOf(newServerPools(t), zapcore.AddSync(io.Discard), config.Configuration{Repository: repository})
	execution.groups = groups
	cfg := config.Configuration{Repository: repository}
	traced := []app.Option{app.WithTracing()}
	needsTracing := func(t assert.TestingT, err error, msgAndArgs ...any) bool {
		return assert.ErrorContains(t, err, "missing type: *telemetry.TraceFileRouter", msgAndArgs...)
	}
	tests := []struct {
		name  string
		graph fx.Option
		// The application options the command executes its graph with.
		opts   []app.Option
		target func() any
		// The graph's outcome without tracing: only a graph that runs scenarios needs it.
		assertUntraced assert.ErrorAssertionFunc
		wantGroups     bool
	}{
		{name: "run", graph: newFxOption(withPlugins(plugin.WithConfigure()), withStepGroups(groups)), opts: traced, target: func() any { return new(runDeps) }, assertUntraced: needsTracing, wantGroups: true},
		{name: "validate", graph: newFxOption(), target: func() any { return new(validateUseCase) }, assertUntraced: assert.NoError},
		{name: "vocabulary", graph: newFxOption(withPlugins(plugin.WithoutSettings())), target: func() any { return new(vocabularyUseCase) }, assertUntraced: assert.NoError},
		{name: "server", graph: newFxOption(asServer(), withStepGroups(groups)), target: func() any { return new(serveDeps) }, assertUntraced: assert.NoError, wantGroups: true},
		{name: "mcp", graph: newFxOption(asStdioServer(), withStepGroups(groups)), target: func() any { return new(mcpDeps) }, assertUntraced: assert.NoError, wantGroups: true},
		{name: "execution", graph: execution.executionGraph("X"), opts: traced, target: func() any { return new(service.Runner) }, assertUntraced: needsTracing, wantGroups: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got struct {
				fx.In
				Encode service.APIEventEncoder
				Groups *procgroup.Registry `optional:"true"`
			}
			base := func(opts ...app.Option) fx.Option {
				return fx.Options(app.NewFxOption(build, cfg, opts...), tt.graph)
			}

			// Act
			validateErr := fx.ValidateApp(base(tt.opts...), fx.Populate(tt.target()))
			buildErr := fx.New(base(tt.opts...), fx.NopLogger, fx.Populate(&got)).Err()
			untracedErr := fx.ValidateApp(base(), fx.Populate(tt.target()))

			// Assert
			require.NoError(t, validateErr)
			require.NoError(t, buildErr)
			tt.assertUntraced(t, untracedErr)
			assert.NotNil(t, got.Encode)
			assert.Equal(t, tt.wantGroups, got.Groups == groups, "the process's groups")
		})
	}
}

// sauron mcp keeps no execution, so its graph builds no store and no cleanup of kept executions, and no web server.
func TestStdioServerGraph(t *testing.T) {
	// Arrange
	logger := &MockBasedLogger{}
	logger.On("LogEvent", mock.Anything)

	// Act
	err := fx.New(app.NewFxOption(build, config.Configuration{Repository: repository}), newFxOption(asStdioServer(), withStepGroups(new(procgroup.Registry))),
		fx.WithLogger(func() fxevent.Logger { return logger }), fx.Populate(new(mcpDeps))).Err()

	// Assert
	require.NoError(t, err)
	var built []string
	for _, call := range logger.Calls {
		switch e := call.Arguments.Get(0).(type) {
		case *fxevent.Run:
			built = append(built, e.Name)
		case *fxevent.Invoking:
			built = append(built, e.FunctionName)
		}
	}
	assert.True(t, slices.ContainsFunc(built, func(name string) bool { return strings.Contains(name, "mcp.newServer") }), "built: %v", built)
	for _, part := range []string{"server.newHookedServer", "execution.newStore", "service.newHookedProjectService"} {
		assert.False(t, slices.ContainsFunc(built, func(name string) bool { return strings.Contains(name, part) }), "%s was built: %v", part, built)
	}
}

// The probe runs as the graph is built, so the command's own outcome, on a cancelled ctx, does not matter.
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
				return runPlan{runFlags: &runFlags{}}.inline(ctx, io.Discard, io.Discard, build, cfg, executionusecase.RunRequest{}, optionsWith(func(o *options) { o.runGraph = []fx.Option{probe} }))
			},
			wantRouter: true,
		},
		{
			name: "serve",
			execute: func(ctx context.Context, probe fx.Option) error {
				return serve(ctx, io.Discard, build, cfg, newOptions(nil).drain, nil, probe)
			},
		},
		{
			name: "validate",
			execute: func(ctx context.Context, probe fx.Option) error {
				return validate(ctx, io.Discard, build, cfg, executionusecase.ValidateRequest{}, probe)
			},
		},
		{
			name: "show vocabulary",
			execute: func(ctx context.Context, probe fx.Option) error {
				return showVocabulary(ctx, io.Discard, build, cfg, "json", probe)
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

// Each command passes the plugins' mode itself: run configures them, so the test plugin refuses its
// setting; validate and serve leave them unconfigured; the vocabulary commands check no setting.
func TestCommandsPluginMode(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	refused := map[string]any{refuseSetting: "refused"}
	unchecked := map[string]any{"retries": "many"}
	tests := []struct {
		name      string
		settings  map[string]any
		execute   func(ctx context.Context, cfg config.Configuration, dir string) error
		assertErr assert.ErrorAssertionFunc
	}{
		{
			name:     "run configures the plugins",
			settings: refused,
			execute: func(ctx context.Context, cfg config.Configuration, dir string) error {
				req := executionusecase.RunRequest{Path: filepath.Join(dir, "a.feature"), ReportDirectory: filepath.Join(dir, "report")}
				return runPlan{runFlags: &runFlags{}}.inline(ctx, io.Discard, io.Discard, build, cfg, req, newOptions(nil))
			},
			assertErr: func(t assert.TestingT, err error, msgAndArgs ...any) bool {
				return assert.ErrorContains(t, err, `plugin "p": refused`, msgAndArgs...)
			},
		},
		{
			name:     "validate does not configure them",
			settings: refused,
			execute: func(ctx context.Context, cfg config.Configuration, dir string) error {
				src, err := projectservice.OpenLocal(filepath.Join(dir, "a.feature"), cfg)
				if err != nil {
					return err
				}
				defer func() { _ = src.Close() }()
				return validate(ctx, io.Discard, build, cfg, executionusecase.ValidateRequest{Source: src})
			},
			assertErr: assert.NoError,
		},
		{
			name:     "serve does not configure them",
			settings: refused,
			execute: func(ctx context.Context, cfg config.Configuration, _ string) error {
				stop := make(chan struct{})
				close(stop)
				return serve(ctx, io.Discard, build, cfg, &drain{drainRequested: stop, state: new(ProcessState)}, nil)
			},
			assertErr: assert.NoError,
		},
		{
			name:     "show vocabulary checks no setting",
			settings: unchecked,
			execute: func(ctx context.Context, cfg config.Configuration, _ string) error {
				return showVocabulary(ctx, io.Discard, build, cfg, "json")
			},
			assertErr: assert.NoError,
		},
		{
			name:     "export vocabulary checks no setting",
			settings: unchecked,
			execute: func(ctx context.Context, cfg config.Configuration, dir string) error {
				return exportVocabulary(ctx, io.Discard, build, cfg, "json", filepath.Join(dir, "vocabulary.json"))
			},
			assertErr: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": "Feature: x\n  Scenario: y\n    Then deploy to \"prod\"\n"})
			cfg := config.Configuration{
				Repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.com", Token: "repository-token"},
				Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci"}},
				EngineName: "argo",
				Log:        config.Log{Level: "error"},
				EnvPrefix:  "SAURON",
				Plugins:    map[string]config.Plugin{"p": {File: self, Settings: tt.settings}},
				Types:      map[string]config.Type{"environment": {Type: config.TypeString}},
			}

			// Act
			err := tt.execute(t.Context(), cfg, dir)

			// Assert
			tt.assertErr(t, err)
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
	fxApp := fxtest.New(t, appGraph(config.Configuration{Repository: repository}, newFxOption(withPlugins(plugin.WithConfigure()), withStepGroups(new(procgroup.Registry))), app.WithTracing()),
		fx.Populate(&runner, &plugins))
	fxApp.RequireStart()
	t.Cleanup(fxApp.RequireStop)

	// Assert
	assert.NotNil(t, runner)
	assert.NotNil(t, plugins)
}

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
		{name: "settings the plugin refuses", settings: map[string]any{refuseSetting: "refused"}, wantMsg: `plugin "p": refused`},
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
			fxApp := fxtest.New(t, appGraph(cfg, newFxOption(withPlugins(plugin.WithConfigure()), withStepGroups(new(procgroup.Registry))), app.WithTracing()), fx.Populate(&uc, &mask))

			// Act
			err := fxApp.Start(t.Context())

			// Assert
			for _, secret := range tt.wantMasked {
				assert.Equal(t, "***", mask.Mask(secret))
			}
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.NoError(t, fxApp.Stop(t.Context()))
		})
	}
}

func TestRunGraphGroupErrorMessage(t *testing.T) {
	conflict := "@sauron_group_a\nFeature: x\n  @sauron_group_b\n  Scenario: s\n    Given a\n"
	plain := "Feature: y\n  Scenario: u\n    Given a\n"
	tests := []struct {
		name  string
		files map[string]string
		// Formatted with the project's path.
		wantMsg string
	}{
		{
			name:    "two scenarios in two groups report the first",
			files:   map[string]string{"a.feature": conflict + "  @sauron_group_c\n  Scenario: t\n    Given a\n", "b.feature": plain},
			wantMsg: "run: runner: group: scenario is in two groups: %s/a.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name:    "two files in two groups report the first path",
			files:   map[string]string{"a.feature": plain, "b.feature": conflict, "c.feature": strings.Replace(conflict, "group_b", "group_c", 1)},
			wantMsg: "run: runner: group: scenario is in two groups: %s/b.feature:4: @sauron_group_a and @sauron_group_b",
		},
		{
			name:    "an invalid group name",
			files:   map[string]string{"a.feature": "Feature: x\n  @sauron_group_deploy,prod\n  Scenario: s\n    Given a\n"},
			wantMsg: "run: runner: group: invalid name: %s/a.feature:3: @sauron_group_deploy,prod: no ',', '~' or '&&'",
		},
		{
			name:  "a later file that cannot be parsed fails first",
			files: map[string]string{"a.feature": conflict, "b.feature": plain + "    Feature: z\n"},
			wantMsg: "run: runner: parser: %s/b.feature: (4:5): expected: #EOF, #TableRow, #DocStringSeparator, #StepLine, " +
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
			project := filepath.Join(writeFiles(t, files), "smoke")
			var uc runUseCase
			fxtest.New(t, appGraph(config.Configuration{Repository: repository}, newFxOption(withPlugins(plugin.WithConfigure()), withStepGroups(new(procgroup.Registry))), app.WithTracing()),
				fx.Populate(&uc))

			// Act
			got, err := uc.Execute(t.Context(), executionusecase.RunRequest{Path: project, Source: sourceOf(t, project), ReportDirectory: filepath.Join(t.TempDir(), "report")})

			// Assert
			assert.Equal(t, model.ExecutionStateErrored, got.FinalState)
			assert.NotEmpty(t, got.ExecutionID)
			assert.EqualError(t, err, fmt.Sprintf(tt.wantMsg, project))
		})
	}
}

func withDiscovery(discovery service.DiscoveryService) fx.Option {
	return fx.Decorate(func(service.DiscoveryService) service.DiscoveryService { return discovery })
}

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
		{
			name:    "a type no configuration defines refuses the plugin",
			wantMsg: `plugin "deployer": sentence "deploy to \"{environment}\"": runtime: "deploy to \"{environment}\"": {environment} is a type no configuration defines`,
		},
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
			settings := map[string]any{refuseSetting: errConfigured.Error()}
			maps.Copy(settings, tt.settings)
			cfg := config.Configuration{
				EnvPrefix:         "SAURON",
				Plugins:           map[string]config.Plugin{"deployer": {File: self, Settings: settings}},
				PluginEnvironment: tt.environment,
				Types:             tt.types,
			}
			var uc validateUseCase
			fxApp := fxtest.New(t, appGraph(cfg, fx.Options(newFxOption(), withDiscovery(&servicemock.MockBasedDiscoveryService{}))), fx.Populate(&uc))

			// Act
			err := fxApp.Start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.NoError(t, fxApp.Stop(t.Context()))
		})
	}
}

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
	fxApp := fxtest.New(t, appGraph(cfg, fx.Options(newFxOption(), withDiscovery(&servicemock.MockBasedDiscoveryService{}))), fx.Populate(&plugins))
	require.NoError(t, fxApp.Start(t.Context()))

	// Act
	got := plugins.List()
	stopErr := fxApp.Stop(t.Context())

	// Assert
	require.NoError(t, stopErr)
	assert.Equal(t, []model.Plugin{{
		Alias: "p", Name: deployerName, Description: deployerDescription, Version: deployerVersion, File: self,
		Settings: []model.PluginSetting{
			{Key: "auth.token", Sensitive: true},
			{Key: "auth.url", Value: "https://vault.local"},
			{Key: "retries", Value: float64(3)},
		},
	}}, got)
	assert.NotContains(t, fmt.Sprintf("%#v", got), "s3cret-token")
}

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
			src := model.FeatureSource{Path: filepath.Join(dir, "a.feature")}
			source := &service.ProjectSource{}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, source).Return([]model.FeatureSource{src}, nil).Once()
			cfg := config.Configuration{
				Plugins: map[string]config.Plugin{"deployer": {File: self, Settings: map[string]any{refuseSetting: errConfigured.Error()}}},
				Types:   map[string]config.Type{"environment": {Type: config.TypeString, Pattern: "^[a-z]+$"}},
			}
			var uc validateUseCase
			fxApp := fxtest.New(t, appGraph(cfg, fx.Options(newFxOption(), withDiscovery(discovery))), fx.Populate(&uc))
			fxApp.RequireStart()
			t.Cleanup(fxApp.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), executionusecase.ValidateRequest{Source: source})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 1)
			if tt.wantMsg == "" {
				assert.Empty(t, got.Feature[0].Problem)
				return
			}
			assert.Equal(t, []executionusecase.ValidateProblem{{Type: "INVALID-VALUE", Line: 3, Reason: tt.wantMsg}}, got.Feature[0].Problem)
		})
	}
}

func TestValidateGraphChecksCoreSentences(t *testing.T) {
	argo := config.Configuration{
		Engines:    map[string]config.Engine{"argo": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", GitRefParameter: "revision"}},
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
		want executionusecase.ValidateProblem
	}{
		{name: "a status it takes", step: "the workflow status should be SUCCEEDED"},
		{name: "a status it refuses", step: "the workflow status should be DONE", want: executionusecase.ValidateProblem{Type: "INVALID-VALUE", Line: 3, Reason: `{status} "DONE": service: unknown status: "DONE"`}},
		{name: "a Git-only step on the repository's own CI", step: "a workflow should be triggered"},
		{name: "a Git-only step on another engine", cfg: argo, step: "a workflow should be triggered", want: executionusecase.ValidateProblem{Type: "UNSUPPORTED-STEP", Line: 3, Reason: integration.ErrNotGitEngine.Error()}},
		{name: "a start on the merge request with no repository named", step: "the workflow is started on the merge request"},
		{name: "a start on the merge request on GitHub's own CI", cfg: github, step: "the workflow is started on the merge request", want: executionusecase.ValidateProblem{Type: "UNSUPPORTED-STEP", Line: 3, Reason: integration.ErrNoMergeRequestStart.Error()}},
		{name: "a step no sentence matches", step: "anything at all", want: executionusecase.ValidateProblem{Type: "UNDEFINED-STEP", Line: 3, Reason: `no sentence matches "anything at all"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, map[string]string{"a.feature": "Feature: x\n  Scenario: y\n    Then " + tt.step + "\n"})
			src := model.FeatureSource{Path: filepath.Join(dir, "a.feature")}
			source := &service.ProjectSource{}
			discovery := &servicemock.MockBasedDiscoveryService{}
			discovery.On("Discover", mock.Anything, source).Return([]model.FeatureSource{src}, nil).Once()
			var uc validateUseCase
			fxApp := fxtest.New(t, appGraph(tt.cfg, fx.Options(newFxOption(), withDiscovery(discovery))), fx.Populate(&uc))
			fxApp.RequireStart()
			t.Cleanup(fxApp.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), executionusecase.ValidateRequest{Source: source})

			// Assert
			require.NoError(t, err)
			require.Len(t, got.Feature, 1)
			if tt.want == (executionusecase.ValidateProblem{}) {
				assert.Empty(t, got.Feature[0].Problem)
				return
			}
			assert.Equal(t, []executionusecase.ValidateProblem{tt.want}, got.Feature[0].Problem)
		})
	}
}

func TestVocabularyGraphStartsThePlugins(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name        string
		settings    map[string]any
		environment map[string]string
	}{
		{name: "a setting the plugin refuses at Configure", settings: map[string]any{refuseSetting: errConfigured.Error()}},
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
			fxApp := fxtest.New(t, appGraph(cfg, newFxOption(withPlugins(plugin.WithoutSettings()))), fx.Populate(&uc))
			fxApp.RequireStart()
			t.Cleanup(fxApp.RequireStop)

			// Act
			got, err := uc.Execute(t.Context(), executionusecase.GetVocabularyRequest{})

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
			fxApp := fx.New(appGraph(config.Configuration{Log: config.Log{Level: "error"}}, newFxOption(withPlugins(plugin.WithoutSettings()))), fx.Populate(&graph))

			// Act
			err := fxApp.Start(t.Context())

			// Assert
			require.NoError(t, err)
			assert.NotNil(t, graph.UseCase)
			_, isSDK := graph.Provider.(*sdktrace.TracerProvider)
			assert.False(t, isSDK, "vocabulary traces nothing")
			require.NoError(t, fxApp.Stop(t.Context()))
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
			fxApp := fx.New(appGraph(config.Configuration{Log: config.Log{Level: "error"}}, fx.Options(newFxOption(), withDiscovery(&servicemock.MockBasedDiscoveryService{}))),
				fx.Populate(&graph))

			// Act
			err := fxApp.Start(t.Context())

			// Assert
			require.NoError(t, err)
			assert.NotNil(t, graph.UseCase)
			_, isSDK := graph.Provider.(*sdktrace.TracerProvider)
			assert.False(t, isSDK, "validate traces nothing")
			require.NoError(t, fxApp.Stop(t.Context()))
		})
	}
}

func TestServerGraph(t *testing.T) {
	self, err := os.Executable()
	require.NoError(t, err)
	tests := []struct {
		name     string
		settings map[string]any
		wantMsg  string
	}{
		{name: "a setting the plugin would refuse if it were configured", settings: map[string]any{refuseSetting: errConfigured.Error()}},
		{name: "a setting its schema refuses", settings: map[string]any{refuseSetting: errConfigured.Error(), "retries": "many"}, wantMsg: `plugin "p": settings: retries: expected a number, got a string`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{
				EnvPrefix: "SAURON",
				Plugins:   map[string]config.Plugin{"p": {File: self, Settings: tt.settings}},
				Types:     map[string]config.Type{"environment": {Type: config.TypeString, Pattern: "^[a-z]+$"}},
			}
			dir := writeFiles(t, map[string]string{"projects/smoke/a.feature": "Feature: x\n  Scenario: y\n    Then deploy to \"prod\"\n", "projects/smoke/index.yaml": projectIndex})
			cfg.Home = dir
			var graph struct {
				fx.In
				Plugins    appusecase.UseCase[executionusecase.ListPluginsRequest, *executionusecase.ListPluginsResult]
				Create     appusecase.UseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]
				Executions service.ExecutionService
			}
			stub := &servicemock.MockBasedRunner{}
			stub.On("Run", mock.Anything, mock.Anything).Return(errBoom).Maybe()
			fxApp := fxtest.New(t, appGraph(cfg, fx.Options(newFxOption(asServer(), withStepGroups(new(procgroup.Registry))),
				fx.Decorate(func(service.Runner) service.Runner { return stub }))), fx.Populate(&graph))

			// Act
			err := fxApp.Start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			t.Cleanup(fxApp.RequireStop)
			assert.NotNil(t, graph.Executions)
			plugins, err := graph.Plugins.Execute(t.Context(), executionusecase.ListPluginsRequest{})
			require.NoError(t, err)
			require.Len(t, plugins.Items, 1)
			assert.Equal(t, "p", plugins.Items[0].ID)

			sub := graph.Executions.Subscribe("", nil)
			t.Cleanup(sub.Close)
			req := executionusecase.CreateExecutionRequest{Name: "Release check", Project: "smoke"}
			created, err := graph.Create.Execute(t.Context(), req)
			require.NoError(t, err)
			t.Cleanup(func() { _ = os.RemoveAll(created.ReportDirectory) })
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
			var e *appusecase.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, appusecase.CodeShuttingDown, e.Code)
		})
	}
}

func TestServerGraphNoSecretReachesTheAPI(t *testing.T) {
	// Arrange
	self, err := os.Executable()
	require.NoError(t, err)
	secrets := []string{"s3cr3t-repository", "s3cret-token"}
	cfg := config.Configuration{
		Repository:        config.Repository{Kind: config.KindGitHub, Token: "s3cr3t-repository", CommitMessage: "test(sauron): a change"},
		EnvPrefix:         "SAURON",
		Plugins:           map[string]config.Plugin{"p": {File: self, Settings: map[string]any{"auth": map[string]any{"url": "https://vault.local/s3cr3t-repository"}}}},
		PluginEnvironment: map[string]string{"SAURON_PLUGIN_P_AUTH_TOKEN": "s3cret-token"},
		Types:             map[string]config.Type{"environment": {Type: config.TypeString}},
		Web:               config.Web{ExecutionCache: config.ExecutionCache{NumberOfRecords: 10, MaximumDuration: time.Hour}},
	}
	dir := writeFiles(t, map[string]string{"projects/smoke/a.feature": "Feature: x\n  Scenario: y\n    Then deploy to \"leak\"\n", "projects/smoke/index.yaml": projectIndex})
	cfg.Home = dir
	var graph struct {
		fx.In
		Create    appusecase.UseCase[executionusecase.CreateExecutionRequest, *executionusecase.CreateExecutionResult]
		Subscribe appusecase.UseCase[executionusecase.SubscribeEventsRequest, *executionusecase.SubscribeEventsResult]
		Scenarios appusecase.UseCase[executionusecase.ListScenariosRequest, *executionusecase.ListScenariosResult]
		Scenario  appusecase.UseCase[executionusecase.GetScenarioRequest, *executionusecase.GetScenarioResult]
	}
	fxApp := fxtest.New(t, appGraph(cfg, newFxOption(asServer(), withStepGroups(new(procgroup.Registry)))), fx.Populate(&graph))
	fxApp.RequireStart()
	t.Cleanup(fxApp.RequireStop)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	// Act
	created, err := graph.Create.Execute(ctx, executionusecase.CreateExecutionRequest{Name: "Release check", Project: "smoke"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(created.ReportDirectory) })
	sub, err := graph.Subscribe.Execute(ctx, executionusecase.SubscribeEventsRequest{LastEventID: created.EventID, ExecutionID: created.ID})
	require.NoError(t, err)
	t.Cleanup(sub.Close)
	var (
		stream strings.Builder
		final  executionusecase.Execution
	)
	for !final.State.Finished() {
		select {
		case ev, open := <-sub.Events:
			require.True(t, open, "the stream closed before the execution finished")
			stream.Write(ev.Data)
			if ev.Type == "ExecutionStateChangeEvent" {
				var env struct {
					Event struct {
						Execution executionusecase.Execution `json:"execution"`
					} `json:"event"`
				}
				require.NoError(t, json.Unmarshal(ev.Data, &env))
				final = env.Event.Execution
			}
		case <-ctx.Done():
			require.FailNow(t, "the execution did not finish")
		}
	}
	scenarios, err := graph.Scenarios.Execute(ctx, executionusecase.ListScenariosRequest{ExecutionID: created.ID})
	require.NoError(t, err)
	require.Len(t, scenarios.Items, 1)
	scenario, err := graph.Scenario.Execute(ctx, executionusecase.GetScenarioRequest{ExecutionID: created.ID, ScenarioID: scenarios.Items[0].ID})
	require.NoError(t, err)

	// Assert
	assert.Equal(t, model.ExecutionStateFailed, final.State)
	require.NotEmpty(t, scenario.Step)
	stepErr := scenario.Step[0].Error
	assert.Contains(t, stepErr, "***")
	for _, secret := range secrets {
		assert.NotContains(t, stepErr, secret)
		assert.NotContains(t, stream.String(), secret)
	}
}

// The graph's stop must wait for the cancelled run before the app pool stops, or the pool refuses the
// run's late task and the stop hangs.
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
	fxApp := fxtest.New(t, appGraph(config.Configuration{Home: t.TempDir(), Repository: repository, Web: config.Web{ExecutionCache: config.ExecutionCache{NumberOfRecords: 10, MaximumDuration: time.Hour}}}, fx.Options(
		newFxOption(asServer(), withStepGroups(new(procgroup.Registry))),
		fx.Decorate(func(in struct {
			fx.In
			Runner        service.Runner
			SuitePondPool pond.Pool `name:"suitePondPool"`
		}) service.Runner {
			return newRunner(in.SuitePondPool)
		}),
	)), fx.Populate(&executions))
	fxApp.RequireStart()
	root := t.TempDir()
	created, err := executions.Schedule(t.Context(), service.ExecutionSpec{
		Name: "Release check", Project: "smoke", Path: filepath.Join(root, "features"), ReportDirectory: filepath.Join(root, "report"), MaximumConcurrency: 1,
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
	err = fxApp.Stop(ctx)

	// Assert
	require.EqualError(t, stopErr, "wait for execution "+created.ID+": context canceled")
	require.NoError(t, err)
	assert.True(t, returned.Load(), "the graph's stop returned before the cancelled run")
	got, err := executions.Get(created.ID)
	require.NoError(t, err)
	assert.Equal(t, model.ExecutionStateStopped, got.State)
}

func stopHookIndex(t *testing.T, logger *MockBasedLogger, part string) int {
	t.Helper()
	var names []string
	for _, call := range logger.Calls {
		if stop, ok := call.Arguments.Get(0).(*fxevent.OnStopExecuting); ok {
			names = append(names, stop.FunctionName)
		}
	}
	i := slices.IndexFunc(names, func(name string) bool { return strings.Contains(name, part) })
	require.NotEqual(t, -1, i, "no stop hook %q in %v", part, names)
	return i
}

func TestServerGraphStopsThePluginsBeforeWaitingForTheRuns(t *testing.T) {
	// Arrange
	logger := &MockBasedLogger{}
	logger.On("LogEvent", mock.Anything)
	fxApp := fxtest.New(t, appGraph(config.Configuration{Home: t.TempDir(), Repository: repository}, newFxOption(asServer(), withStepGroups(new(procgroup.Registry)))),
		fx.WithLogger(func() fxevent.Logger { return logger }), fx.Invoke(func(serveDeps) {}))
	fxApp.RequireStart()

	// Act
	fxApp.RequireStop()

	// Assert
	assert.Less(t, stopHookIndex(t, logger, "grpcRegistry).stop"), stopHookIndex(t, logger, "scheduler).Stop"))
}
