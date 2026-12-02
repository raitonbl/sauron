package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
	"github.com/raitonbl/sauron/plugin-sdk/step"
	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

func TestNewGrpcRegistry(t *testing.T) {
	tests := []struct {
		name            string
		setup           func(t *testing.T, home, elsewhere string) map[string]config.Plugin
		wantPathByAlias func(home, elsewhere string) map[string]string
		wantMsg         string
	}{
		{
			name:            "none declared",
			setup:           func(*testing.T, string, string) map[string]config.Plugin { return nil },
			wantPathByAlias: func(string, string) map[string]string { return map[string]string{} },
		},
		{
			name: "relative to the plugin home, or absolute",
			setup: func(t *testing.T, home, elsewhere string) map[string]config.Plugin {
				writeScript(t, filepath.Join(home, "plugin", "registry.plugin"), 0o755)
				writeScript(t, filepath.Join(home, "plugin", "acme", "nexus"), 0o755)
				writeScript(t, filepath.Join(elsewhere, "argo"), 0o755)
				return map[string]config.Plugin{
					"registry": {File: "registry.plugin", Settings: map[string]any{"url": "https://nexus.local"}},
					"nexus":    {File: "acme/nexus"},
					"argo":     {File: filepath.Join(elsewhere, "argo")},
				}
			},
			wantPathByAlias: func(home, elsewhere string) map[string]string {
				return map[string]string{
					"registry": filepath.Join(home, "plugin", "registry.plugin"),
					"nexus":    filepath.Join(home, "plugin", "acme", "nexus"),
					"argo":     filepath.Join(elsewhere, "argo"),
				}
			},
		},
		{
			name: "a symlink to a plugin",
			setup: func(t *testing.T, home, elsewhere string) map[string]config.Plugin {
				writeScript(t, filepath.Join(elsewhere, "registry"), 0o755)
				require.NoError(t, os.MkdirAll(filepath.Join(home, "plugin"), 0o755))
				require.NoError(t, os.Symlink(filepath.Join(elsewhere, "registry"), filepath.Join(home, "plugin", "registry.plugin")))
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			wantPathByAlias: func(home, _ string) map[string]string {
				return map[string]string{"registry": filepath.Join(home, "plugin", "registry.plugin")}
			},
		},
		{
			name: "a missing file",
			setup: func(*testing.T, string, string) map[string]config.Plugin {
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			wantMsg: `plugin "registry": file: stat`,
		},
		{
			name: "a directory",
			setup: func(t *testing.T, home, _ string) map[string]config.Plugin {
				require.NoError(t, os.MkdirAll(filepath.Join(home, "plugin", "registry.plugin"), 0o755))
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			wantMsg: "registry.plugin is a directory, not a file",
		},
		{
			name: "a file that cannot be executed",
			setup: func(t *testing.T, home, _ string) map[string]config.Plugin {
				writeScript(t, filepath.Join(home, "plugin", "registry.plugin"), 0o644)
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			wantMsg: "registry.plugin is not executable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home, elsewhere := t.TempDir(), t.TempDir()
			cfg := config.Configuration{Home: home, Plugins: tt.setup(t, home, elsewhere), Types: map[string]config.Type{"environment": {Type: config.TypeString}}}
			var r *grpcRegistry

			// Act
			err := fx.New(pluginGraph(cfg), fx.Populate(&r)).Err()

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			got := make(map[string]string, len(r.plugins))
			for alias, p := range r.plugins {
				got[alias] = p.executablePath
				assert.Equal(t, cfg.Plugins[alias].Settings, p.settings, alias)
			}
			assert.Equal(t, tt.wantPathByAlias(home, elsewhere), got)
			assert.False(t, r.configure, "a graph without WithConfigure only launches")
			assert.True(t, r.checkSettings, "a graph without WithoutSettings checks the settings")
		})
	}
}

func TestGrpcRegistryStart(t *testing.T) {
	tests := []struct {
		name                        string
		exts                        func() map[string]*MockBasedPluginExtension
		launchErr                   map[string]error
		configure                   bool
		wantPatterns                []string
		wantConfigureCallsPerPlugin int
		wantMsg                     string
		wantClosed                  []string
	}{
		{
			name: "every plugin's sentences, plugins in alias order",
			exts: func() map[string]*MockBasedPluginExtension {
				return map[string]*MockBasedPluginExtension{"registry": extensionDeclaring(`the image "{string}" should exist`), "nexus": extensionDeclaring(`the package "{string}" should have version "{string}"`)}
			},
			wantPatterns: []string{`the package "{string}" should have version "{string}"`, `the image "{string}" should exist`},
		},
		{
			name: "every plugin configured with its settings once all launched",
			exts: func() map[string]*MockBasedPluginExtension {
				return map[string]*MockBasedPluginExtension{"registry": configurableExtension("registry", nil, `the image "{string}" should exist`), "nexus": configurableExtension("nexus", nil, `x`)}
			},
			configure:                   true,
			wantPatterns:                []string{`x`, `the image "{string}" should exist`},
			wantConfigureCallsPerPlugin: 1,
		},
		{
			name: "settings a plugin rejects stop every launched plugin",
			exts: func() map[string]*MockBasedPluginExtension {
				return map[string]*MockBasedPluginExtension{"a": configurableExtension("a", errBoom, `x`), "b": extensionDeclaring(`y`)}
			},
			configure:  true,
			wantMsg:    `plugin "a": boom`,
			wantClosed: []string{"a", "b"},
		},
		{
			name: "a plugin that does not start",
			exts: func() map[string]*MockBasedPluginExtension {
				return map[string]*MockBasedPluginExtension{"a": extensionDeclaring(`x`), "b": nil}
			},
			launchErr:  map[string]error{"b": errBoom},
			wantMsg:    `plugin "b": boom`,
			wantClosed: []string{"a"},
		},
		{
			name: "a plugin without capabilities",
			exts: func() map[string]*MockBasedPluginExtension {
				ext := &MockBasedPluginExtension{}
				ext.On("Capabilities", mock.Anything).Return(nil, errBoom)
				ext.On("Close").Return(nil)
				return map[string]*MockBasedPluginExtension{"a": ext}
			},
			wantMsg:    `plugin "a": boom`,
			wantClosed: []string{"a"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			exts := tt.exts()
			r := unstartedRegistry(t, exts, tt.launchErr)
			r.configure = tt.configure

			// Act
			err := r.start(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				for _, name := range tt.wantClosed {
					exts[name].AssertCalled(t, "Close")
				}
				assert.Empty(t, r.launched)
				return
			}
			require.NoError(t, err)
			for _, ext := range exts {
				ext.AssertNumberOfCalls(t, "Configure", tt.wantConfigureCallsPerPlugin)
			}
			assert.Equal(t, tt.wantPatterns, launchedTexts(r))
		})
	}
}

func TestGrpcRegistryStartResolvesSettings(t *testing.T) {
	tests := []struct {
		name string
		// Every plugin's schema is vaultSchema.
		settings      map[string]map[string]any
		environment   map[string]string
		checkSettings bool
		configure     bool
		// By plugin; one absent is not configured.
		wantConfigured map[string]map[string]any
		wantMasked     []string
		wantUnmasked   []string
		wantMsg        string
	}{
		{
			name:     "the resolved settings sent to Configure, the environment's over the configuration's",
			settings: map[string]map[string]any{"vault": {"retries": "3", "name": "vault"}, "other": nil},
			environment: map[string]string{
				"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token", "SAURON_PLUGIN_VAULT_AUTH_URL": "https://vault.local", "SAURON_PLUGIN_VAULT_RETRIES": "5",
			},
			checkSettings: true,
			configure:     true,
			wantConfigured: map[string]map[string]any{
				"vault": {"retries": float64(5), "name": "vault", "auth": map[string]any{"url": "https://vault.local", "token": "s3cret-token"}},
				"other": {},
			},
			wantMasked: []string{"s3cret-token"},
		},
		{
			name: "every failure reported, the variables' first, then by plugin and path, the sensitive values masked",
			settings: map[string]map[string]any{
				"a": {"auth": map[string]any{"url": "https://vault.local", "token": "s3cret-token"}},
				"b": {"tokn": "x", "hosts": "h"},
			},
			environment:   map[string]string{"SAURON_PLUGIN_A_RETRIES": "many", "SAURON_PLUGIN_C_TOKEN": "s3cret-stale", "SAURON_PLUGIN_B_AUTH_PIN": "s3cret-pin"},
			checkSettings: true,
			configure:     true,
			wantMasked:    []string{"s3cret-token", "s3cret-pin"},
			wantMsg: "SAURON_PLUGIN_C_TOKEN: names no setting of a configured plugin\n" +
				"plugin \"a\": settings: auth.token: is sensitive: set SAURON_PLUGIN_A_AUTH_TOKEN\n" +
				"plugin \"a\": settings: SAURON_PLUGIN_A_RETRIES: not a number\n" +
				"plugin \"b\": settings: SAURON_PLUGIN_B_AUTH_PIN: not a number\n" +
				"plugin \"b\": settings: hosts: expected a list of strings, got a string\n" +
				"plugin \"b\": settings: tokn: unknown attribute",
		},
		{
			name:          "a required sensitive setting is required when the plugins are configured",
			settings:      map[string]map[string]any{"vault": {"auth": map[string]any{"url": "https://vault.local"}}},
			checkSettings: true,
			configure:     true,
			wantMsg:       `plugin "vault": settings: auth.token: is required`,
		},
		{
			name:          "without Configure a required sensitive setting may be absent, and the rest is checked",
			settings:      map[string]map[string]any{"vault": {"auth": map[string]any{"url": "https://vault.local"}}},
			environment:   map[string]string{"SAURON_PLUGIN_VAULT_AUTH_PIN": "424242"},
			checkSettings: true,
			wantMasked:    []string{"424242"},
		},
		{
			name:          "without Configure a setting the schema refuses still fails",
			settings:      map[string]map[string]any{"vault": {"retries": "many"}},
			checkSettings: true,
			wantMsg:       `plugin "vault": settings: retries: expected a number, got a string`,
		},
		{
			name:         "without the settings stage nothing is checked, read or masked",
			settings:     map[string]map[string]any{"vault": {"tokn": "x", "auth": map[string]any{"token": "s3cret-token"}}},
			environment:  map[string]string{"SAURON_PLUGIN_GONE_TOKEN": "s3cret-stale"},
			wantUnmasked: []string{"s3cret-token", "s3cret-stale"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			mask := &config.SecretMask{}
			r := &grpcRegistry{
				plugins: map[string]declaredPlugin{}, pool: newPool(t, 2), mask: mask,
				envPrefix: "SAURON", pluginEnvironment: tt.environment, checkSettings: tt.checkSettings, configure: tt.configure,
			}
			exts := declareVaultPlugins(r, tt.settings, tt.wantConfigured)

			// Act
			err := r.start(t.Context())
			stopErr := r.stop(t.Context())

			// Assert
			assert.NoError(t, stopErr)
			for _, secret := range tt.wantMasked {
				assert.Equal(t, "***", mask.Mask(secret))
			}
			for _, secret := range tt.wantUnmasked {
				assert.Equal(t, secret, mask.Mask(secret))
			}
			for _, ext := range exts {
				ext.AssertExpectations(t)
			}
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
		})
	}
}

// The operator set the variable, so the settings it would set are not also reported missing.
func TestGrpcRegistryStartReportsASetSharedVariableOnce(t *testing.T) {
	// Arrange
	r := &grpcRegistry{
		plugins: map[string]declaredPlugin{}, pool: newPool(t, 2), mask: &config.SecretMask{},
		envPrefix: "SAURON", pluginEnvironment: map[string]string{"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token"},
		checkSettings: true, configure: true,
	}
	exts := declareVaultPlugins(r, map[string]map[string]any{"vault": {"auth": map[string]any{"url": "https://vault.local"}}}, nil)
	vaultAuth := &MockBasedPluginExtension{}
	vaultAuth.On("Capabilities", mock.Anything).Return(pluginCapabilities{schema: extension.Schema{"token": {Type: extension.TypeString, Required: true}}}, nil)
	vaultAuth.On("Close").Return(nil)
	exts["vault_auth"] = vaultAuth
	r.plugins["vault_auth"] = declaredPlugin{}

	// Act
	err := r.start(t.Context())

	// Assert
	assert.EqualError(t, err, `SAURON_PLUGIN_VAULT_AUTH_TOKEN names plugin "vault" attribute auth.token and plugin "vault_auth" attribute token`)
	for _, ext := range exts {
		ext.AssertExpectations(t)
	}
}

// Each plugin expects Configure with its entry of configured, if any, and nothing else.
func declareVaultPlugins(r *grpcRegistry, settings, configured map[string]map[string]any) map[string]*MockBasedPluginExtension {
	exts := map[string]*MockBasedPluginExtension{}
	for name := range settings {
		ext := &MockBasedPluginExtension{}
		ext.On("Capabilities", mock.Anything).Return(pluginCapabilities{schema: vaultSchema}, nil)
		ext.On("Close").Return(nil)
		if want, ok := configured[name]; ok {
			ext.On("Configure", mock.Anything, extension.Configuration{Settings: want}).Return(nil).Once()
		}
		exts[name] = ext
		r.plugins[name] = declaredPlugin{settings: settings[name]}
	}
	r.launcher = func(alias, _ string) (pluginExtension, error) { return exts[alias], nil }
	return exts
}

func TestGrpcRegistryLaunchesConcurrently(t *testing.T) {
	// Arrange
	aStarted, bStarted := make(chan struct{}), make(chan struct{})
	launches := map[string]func() (pluginExtension, error){
		"a": func() (pluginExtension, error) {
			close(aStarted)
			return extensionDeclaring(`a`), awaitOrStall(bStarted)
		},
		"b": func() (pluginExtension, error) {
			close(bStarted)
			return extensionDeclaring(`b`), awaitOrStall(aStarted)
		},
	}
	r := &grpcRegistry{pool: newPool(t, 2), plugins: map[string]declaredPlugin{"a": {}, "b": {}},
		launcher: func(alias, _ string) (pluginExtension, error) { return launches[alias]() }}

	// Act
	err := r.start(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, launchedAliases(r))
}

func TestGrpcRegistryLaunchedInNameOrderWhateverTheFinishOrder(t *testing.T) {
	// Arrange
	cDone, bDone := make(chan struct{}), make(chan struct{})
	launches := map[string]func() (pluginExtension, error){
		"a": func() (pluginExtension, error) { return extensionDeclaring(`a`), awaitOrStall(bDone) },
		"b": func() (pluginExtension, error) {
			defer close(bDone)
			return extensionDeclaring(`b`), awaitOrStall(cDone)
		},
		"c": func() (pluginExtension, error) {
			defer close(cDone)
			return extensionDeclaring(`c`), nil
		},
	}
	r := &grpcRegistry{pool: newPool(t, 3), plugins: map[string]declaredPlugin{"a": {}, "b": {}, "c": {}},
		launcher: func(alias, _ string) (pluginExtension, error) { return launches[alias]() }}

	// Act
	err := r.start(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, launchedAliases(r))
	assert.Equal(t, []string{"a", "b", "c"}, launchedTexts(r))
}

func TestGrpcRegistryLaunchAllOnAPoolOfOne(t *testing.T) {
	// Arrange
	exts := map[string]*MockBasedPluginExtension{"a": extensionDeclaring(`a`), "b": extensionDeclaring(`b`)}
	r := unstartedRegistry(t, exts, nil)
	r.pool = newPool(t, 1)

	// Act
	err := r.start(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, launchedAliases(r))
}

func TestGrpcRegistryLaunchAllRecoversAPanic(t *testing.T) {
	tests := []struct {
		name    string
		panic   any
		wantErr []error
	}{
		{name: "a panic in a plugin start fails with an error", panic: "boom", wantErr: []error{pond.ErrPanic}},
		{name: "a panic with an error keeps that error", panic: errBoom, wantErr: []error{pond.ErrPanic, errBoom}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			appPondPool := pond.NewPool(0, pond.WithoutPanicRecovery())
			t.Cleanup(appPondPool.StopAndWait)
			ok := extensionDeclaring(`b`)
			r := unstartedRegistry(t, map[string]*MockBasedPluginExtension{"a": nil, "b": ok}, nil)
			r.pool = appPondPool.NewSubpool(2)
			r.launcher = func(alias, _ string) (pluginExtension, error) {
				if alias == "a" {
					panic(tt.panic)
				}
				return ok, nil
			}

			// Act
			err := r.start(t.Context())

			// Assert
			for _, want := range tt.wantErr {
				require.ErrorIs(t, err, want)
			}
			assert.ErrorContains(t, err, "task panicked: boom, ")
			ok.AssertCalled(t, "Close")
		})
	}
}

func TestGrpcRegistryLaunchAllReportsEveryFailureAndStopsWhatStarted(t *testing.T) {
	// Arrange
	ok := extensionDeclaring(`b`)
	r := unstartedRegistry(t, map[string]*MockBasedPluginExtension{"a": nil, "b": ok, "c": nil}, map[string]error{"a": errBoom, "c": errOther})

	// Act
	err := r.start(t.Context())

	// Assert
	assert.ErrorIs(t, err, errBoom)
	assert.ErrorIs(t, err, errOther)
	assert.EqualError(t, err, "plugin \"a\": boom\nplugin \"c\": other")
	ok.AssertCalled(t, "Close")
	assert.Empty(t, r.launched)
}

func TestGrpcRegistryLaunchAllKeepsMetadata(t *testing.T) {
	// Arrange
	r := unstartedRegistry(t, map[string]*MockBasedPluginExtension{"registry": extensionDeclaring(`x`)}, nil)

	// Act
	err := r.start(t.Context())

	// Assert
	require.NoError(t, err)
	require.Len(t, r.launched, 1)
	assert.Equal(t, testMetadata, r.launched[0].metadata)
}

func TestGrpcRegistryLaunchAllRefusesEmptyMetadata(t *testing.T) {
	// Arrange
	nameless := &MockBasedPluginExtension{}
	nameless.On("Capabilities", mock.Anything).Return(nil, errors.New("plugin: capabilities: metadata: name is required"))
	nameless.On("Close").Return(nil)
	ok := extensionDeclaring(`b`)
	r := unstartedRegistry(t, map[string]*MockBasedPluginExtension{"a": nameless, "b": ok}, nil)

	// Act
	err := r.start(t.Context())

	// Assert
	assert.EqualError(t, err, `plugin "a": plugin: capabilities: metadata: name is required`)
	nameless.AssertCalled(t, "Close")
	ok.AssertCalled(t, "Close")
	assert.Empty(t, r.launched)
}

func launchedAliases(r *grpcRegistry) []string {
	var out []string
	for _, p := range r.launched {
		out = append(out, p.alias)
	}
	return out
}

func launchedTexts(r *grpcRegistry) []string {
	var out []string
	for _, p := range r.launched {
		for _, c := range p.sentences {
			out = append(out, c.Expression.Text)
		}
	}
	return out
}

func TestGrpcRegistryStop(t *testing.T) {
	// Arrange
	a, b := &MockBasedPluginExtension{}, &MockBasedPluginExtension{}
	a.On("Close").Return(errBoom).Once()
	b.On("Close").Return(nil).Once()
	r := &grpcRegistry{launched: []launchedPlugin{{alias: "a", ext: a}, {alias: "b", ext: b}}}

	// Act
	err := r.stop(t.Context())

	// Assert
	assert.ErrorIs(t, err, errBoom)
	mock.AssertExpectationsForObjects(t, a, b)
	assert.Empty(t, r.launched)
}

func typesOf(t *testing.T, custom map[string]config.Type) runtime.ParameterTypes {
	t.Helper()
	types, err := runtime.NewParameterTypes(custom)
	require.NoError(t, err)
	return types
}

func TestGrpcRegistryDefinitions(t *testing.T) {
	deploy := extension.Capability{
		Expression: expression.MustParse(`deploy to {environment}`), Operation: "/acme.v1.Service/Deploy",
		Description: "Deploys.", Example: `deploy to "prod"`,
	}
	unknown := extension.Capability{Expression: expression.Expression{Text: `job {name} exists`, Words: []string{"job ", " exists"}, Parameters: []expression.Parameter{{Name: "name", Type: "name"}}}}
	exists := extension.Capability{Expression: expression.MustParse(`the image "{string}" should exist`)}
	environment := map[string]config.Type{"environment": {Type: config.TypeString}}
	tests := []struct {
		name     string
		launched []launchedPlugin
		types    map[string]config.Type
		want     []integration.SentenceDefinition
		wantMsg  string
	}{
		{name: "before the plugins launch"},
		{
			name: "every launched plugin's sentence, an expectation from its plugin",
			launched: []launchedPlugin{
				{alias: "deployer", sentences: []extension.Capability{deploy}},
				{alias: "registry", sentences: []extension.Capability{exists}},
			},
			types: environment,
			want: []integration.SentenceDefinition{
				{Keyword: "Then", Text: `deploy to {environment}`, Description: "Deploys.", Example: `deploy to "prod"`, Source: "deployer"},
				{Keyword: "Then", Text: `the image "{string}" should exist`, Source: "registry"},
			},
		},
		{
			name:     "a custom placeholder the configuration does not define is kept: a project may define it",
			launched: []launchedPlugin{{alias: "deployer", sentences: []extension.Capability{deploy}}},
			want: []integration.SentenceDefinition{
				{Keyword: "Then", Text: `deploy to {environment}`, Description: "Deploys.", Example: `deploy to "prod"`, Source: "deployer"},
			},
		},
		{
			name:     "a parameter type Sauron cannot capture",
			launched: []launchedPlugin{{alias: "a", sentences: []extension.Capability{unknown}}},
			wantMsg:  `plugin "a": sentence "job {name} exists": runtime: "job {name} exists": {name} has no capture`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := &grpcRegistry{launched: tt.launched}

			// Act
			got, err := r.Definitions(t.Context(), typesOf(t, tt.types))

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			for i := range got {
				assert.Equal(t, got[i].Text, got[i].Declaration.Text)
				assert.NotNil(t, got[i].Bind)
				got[i].Declaration, got[i].Bind = runtime.Declaration{}, nil
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

// As the catalog does, with a binder that opens and seals the State around each step.
func bindAll(t *testing.T, r *grpcRegistry, types runtime.ParameterTypes, shared *runtime.State) map[string]any {
	t.Helper()
	definitions, err := r.Definitions(t.Context(), types)
	require.NoError(t, err)
	b := runtime.NewBinder(nil, runtime.WithStepScope(shared.Open, shared.Seal))
	bound := map[string]any{}
	for _, d := range definitions {
		stepFunc, err := b.StepFunc(d.Declaration, d.Bind(integration.ScenarioScope{State: shared}))
		require.NoError(t, err)
		bound[d.Text] = stepFunc
	}
	return bound
}

func TestGrpcRegistryDefinitionsBind(t *testing.T) {
	errFailed := errors.New("the image does not exist")
	const declaration = `the image "{string}" should exist in registry "{string}"`
	ref := step.GitRef{Branch: "main", SHA: "abc"}
	workflow := step.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name       string
		resp       extension.Response
		err        error
		wantErr    error
		wantMsg    string
		wantValues map[string]any
		wantFiles  map[string]string
	}{
		{name: "the sentence holds", wantValues: map[string]any{"tag": "1.0"}},
		{name: "the sentence fails", resp: extension.Response{Error: errFailed}, wantErr: errFailed, wantValues: map[string]any{"tag": "1.0"}},
		{name: "the plugin cannot check it", err: errBoom, wantErr: errBoom, wantValues: map[string]any{"tag": "1.0"}},
		{
			name: "its changes are applied in order",
			resp: extension.Response{Changes: []extension.Change{
				{Key: "digest", Value: "sha256:1", Action: extension.ActionSet},
				{Key: "tag", Action: extension.ActionUnset},
				{Key: "size", Value: int64(3), Action: extension.ActionSet},
			}},
			wantValues: map[string]any{"digest": "sha256:1", "size": int64(3)},
		},
		{
			name:       "a change with a key that is not a name fails the step",
			resp:       extension.Response{Changes: []extension.Change{{Key: "my-key", Value: "x", Action: extension.ActionSet}}},
			wantErr:    step.ErrKey,
			wantMsg:    `plugin "registry"`,
			wantValues: map[string]any{"tag": "1.0"},
		},
		{
			name: "its file changes are applied in order, after the values'",
			resp: extension.Response{
				Changes: []extension.Change{{Key: "digest", Value: "sha256:1", Action: extension.ActionSet}},
				FileChanges: []extension.FileChange{
					{Name: "log", Path: "/tmp/s/log.txt", Action: extension.ActionSet},
					{Name: "report", Action: extension.ActionUnset},
				},
			},
			wantValues: map[string]any{"tag": "1.0", "digest": "sha256:1"},
			wantFiles:  map[string]string{"log": "/tmp/s/log.txt"},
		},
		{
			name:       "a file outside the scenario's folder fails the step",
			resp:       extension.Response{FileChanges: []extension.FileChange{{Name: "log", Path: "/etc/passwd", Action: extension.ActionSet}}},
			wantErr:    step.ErrOutsideDir,
			wantMsg:    `plugin "registry"`,
			wantValues: map[string]any{"tag": "1.0"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			wantFiles := tt.wantFiles
			if wantFiles == nil {
				wantFiles = map[string]string{"report": "/tmp/s/report.json"}
			}
			shared := runtime.NewState()
			shared.SetDir("/tmp/s")
			shared.Open()
			require.NoError(t, shared.SetFile("report", "report.json"))
			require.NoError(t, shared.Set("tag", "1.0"))
			require.NoError(t, shared.SetGitRef(ref))
			require.NoError(t, shared.SetWorkflow(workflow))
			shared.Seal()
			ext := &MockBasedPluginExtension{}
			ext.On("Execute", mock.Anything, extension.Request{
				Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: &ref, Workflow: &workflow,
				Files:     extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"}),
				Method:    "/acme.v1.Registry/ImageShouldExist",
				Arguments: []any{"x:1", "internal"},
			}).Return(tt.resp, tt.err).Once()
			r := registryWithLaunched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldExist")

			// Act
			bound := bindAll(t, r, typesOf(t, nil), shared)
			ctx, err := callStep(t, bound[declaration], "x:1", "internal")

			// Assert
			assert.Equal(t, t.Context(), ctx)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantValues, shared.Snapshot())
			assert.Equal(t, wantFiles, shared.Files())
			assert.ErrorIs(t, shared.Set("late", "x"), runtime.ErrSealed, "sealed once the step ends")
			ext.AssertExpectations(t)
		})
	}
}

func TestGrpcRegistryDefinitionsBindBeforeAnyAction(t *testing.T) {
	// Arrange
	const declaration = `the image "{string}" should exist`
	shared := runtime.NewState()
	ext := &MockBasedPluginExtension{}
	ext.On("Execute", mock.Anything, extension.Request{
		Values: extension.NewValues(map[string]any{}), Files: extension.NewFiles("", nil),
		Method:    "/acme.v1.Registry/ImageShouldExist",
		Arguments: []any{"x:1"},
	}).Return(extension.Response{}, nil).Once()
	r := registryWithLaunched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldExist")

	// Act
	bound := bindAll(t, r, typesOf(t, nil), shared)
	_, err := callStep(t, bound[declaration], "x:1")

	// Assert
	require.NoError(t, err)
	ext.AssertExpectations(t)
}

func TestGrpcRegistryDefinitionsSendTypedValues(t *testing.T) {
	// Arrange
	const declaration = `the image "{string}" should be at most {size} in {table}`
	table := &godog.Table{Rows: []*messages.PickleTableRow{
		{Cells: []*messages.PickleTableCell{{Value: "registry"}}},
		{Cells: []*messages.PickleTableCell{{Value: "internal"}}},
	}}
	ext := &MockBasedPluginExtension{}
	ext.On("Execute", mock.Anything, extension.Request{Values: extension.NewValues(map[string]any{}), Files: extension.NewFiles("", nil), Method: "/acme.v1.Registry/ImageShouldBeAtMost", Arguments: []any{
		"x:1", step.Size(1_500_000), step.Table{Header: []string{"registry"}, Rows: [][]string{{"internal"}}},
	}}).Return(extension.Response{}, nil).Once()
	r := registryWithLaunched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldBeAtMost")

	// Act
	bound := bindAll(t, r, typesOf(t, nil), runtime.NewState())
	_, err := callStep(t, bound[declaration], "x:1", "1.5MB", table)

	// Assert
	require.NoError(t, err)
	ext.AssertExpectations(t)
}

func TestGrpcRegistryDefinitionsFailAValueThatDoesNotConvert(t *testing.T) {
	// Arrange
	const declaration = `the log should match "{regexp}"`
	r := registryWithLaunched("logs", &MockBasedPluginExtension{}, declaration, "/acme.v1.Logs/Match")

	// Act
	bound := bindAll(t, r, typesOf(t, nil), runtime.NewState())
	_, err := callStep(t, bound[declaration], "(unclosed")

	// Assert
	assert.ErrorContains(t, err, `{regexp} "(unclosed"`)
}

const deployerService = "acme.deployer.v1.DeployerService"

// Its operation takes the base values of its sentence's custom placeholders.
type deployer struct {
	mock.Mock
}

func (d *deployer) Close() error { return nil }

func (d *deployer) Deploy(_ context.Context, _ extension.Request, service, environment string, replicas int) (extension.Response, error) {
	return extension.Response{}, d.Called(service, environment, replicas).Error(0)
}

func TestGrpcRegistryCustomTypes(t *testing.T) {
	const sentence = `"{service}" is deployed to {environment} with {replicas} replicas`
	types := map[string]config.Type{
		"service":     {Type: config.TypeString, Pattern: "^[a-z]+$"},
		"environment": {Type: config.TypeString, Enum: []any{"dev", "prod"}},
		"replicas":    {Type: config.TypeInteger, Minimum: new(1.0), Maximum: new(5.0)},
	}
	tests := []struct {
		name    string
		args    []any
		setup   func(*deployer)
		wantMsg string
	}{
		{
			name:  "the operation receives the base values",
			args:  []any{"api", "prod", "3"},
			setup: func(d *deployer) { d.On("Deploy", "api", "prod", 3).Return(nil).Once() },
		},
		{
			name:    "an integer the type refuses fails before the operation",
			args:    []any{"api", "prod", "9"},
			setup:   func(*deployer) {},
			wantMsg: `{replicas} "9": greater than 5`,
		},
		{
			name:    "a string the type refuses fails before the operation",
			args:    []any{"API", "dev", "1"},
			setup:   func(*deployer) {},
			wantMsg: `{service} "API": does not match ^[a-z]+$`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			d := &deployer{}
			tt.setup(d)
			factory := factoryOf(d, extension.Capability{
				Expression: expression.MustParse(sentence),
				Operation:  "/" + deployerService + "/Deploy",
			})
			client := serve(t, factory, nil, extension.WithService(deployerService, (*deployer)(nil)))
			r := &grpcRegistry{
				plugins:       map[string]declaredPlugin{"deployer": {}},
				launcher:      func(string, string) (pluginExtension, error) { return client, nil },
				pool:          newPool(t, 1),
				mask:          &config.SecretMask{},
				checkSettings: true,
				configure:     true,
			}
			require.NoError(t, r.start(t.Context()))
			t.Cleanup(func() { _ = r.stop(t.Context()) })
			bound := bindAll(t, r, typesOf(t, types), runtime.NewState())

			// Act
			_, err := callStep(t, bound[sentence], tt.args...)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
			} else {
				assert.NoError(t, err)
			}
			d.AssertExpectations(t)
		})
	}
}
