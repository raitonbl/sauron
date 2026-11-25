package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/plugin-sdk/extension"
	"github.com/delfimarime/sauron/plugin-sdk/step"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

func TestNewGrpcRegistry(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T, home, elsewhere string) map[string]config.Plugin
		want    func(home, elsewhere string) map[string]string // name ⇒ path
		wantMsg string
	}{
		{
			name:  "none declared",
			setup: func(*testing.T, string, string) map[string]config.Plugin { return nil },
			want:  func(string, string) map[string]string { return map[string]string{} },
		},
		{
			name: "relative to the plugin home, or absolute",
			setup: func(t *testing.T, home, elsewhere string) map[string]config.Plugin {
				write(t, filepath.Join(home, "plugin", "registry.plugin"), 0o755)
				write(t, filepath.Join(home, "plugin", "acme", "nexus"), 0o755)
				write(t, filepath.Join(elsewhere, "argo"), 0o755)
				return map[string]config.Plugin{
					"registry": {File: "registry.plugin", Settings: map[string]any{"url": "https://nexus.local"}},
					"nexus":    {File: "acme/nexus"},
					"argo":     {File: filepath.Join(elsewhere, "argo")},
				}
			},
			want: func(home, elsewhere string) map[string]string {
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
				write(t, filepath.Join(elsewhere, "registry"), 0o755)
				require.NoError(t, os.MkdirAll(filepath.Join(home, "plugin"), 0o755))
				require.NoError(t, os.Symlink(filepath.Join(elsewhere, "registry"), filepath.Join(home, "plugin", "registry.plugin")))
				return map[string]config.Plugin{"registry": {File: "registry.plugin"}}
			},
			want: func(home, _ string) map[string]string {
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
				write(t, filepath.Join(home, "plugin", "registry.plugin"), 0o644)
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
			err := fx.New(graph(cfg), fx.Populate(&r)).Err()

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			got := make(map[string]string, len(r.plugins))
			for name, p := range r.plugins {
				got[name] = p.path
				assert.Equal(t, extension.Configuration{Settings: cfg.Plugins[name].Settings}, p.settings, name)
			}
			assert.Equal(t, tt.want(home, elsewhere), got)
			assert.False(t, r.configure, "a graph without WithConfigure only launches")
		})
	}
}

func TestGrpcRegistryStart(t *testing.T) {
	tests := []struct {
		name         string
		exts         func() map[string]*MockBasedExtension
		launchErr    map[string]error
		configure    bool
		wantPatterns []string
		// wantConfigures is how many times each plugin is configured.
		wantConfigures int
		wantMsg        string
		wantClosed     []string
	}{
		{
			name: "every plugin's sentences, plugins in name order",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"registry": capable(`the image "{string}" should exist`), "nexus": capable(`the package "{string}" should have version "{string}"`)}
			},
			wantPatterns: []string{`the package "{string}" should have version "{string}"`, `the image "{string}" should exist`},
		},
		{
			name: "every plugin configured with its settings once all launched",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"registry": configurable("registry", nil, `the image "{string}" should exist`), "nexus": configurable("nexus", nil, `x`)}
			},
			configure:      true,
			wantPatterns:   []string{`x`, `the image "{string}" should exist`},
			wantConfigures: 1,
		},
		{
			name: "settings a plugin rejects stop every launched plugin",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"a": configurable("a", errBoom, `x`), "b": capable(`y`)}
			},
			configure:  true,
			wantMsg:    `plugin "a": boom`,
			wantClosed: []string{"a", "b"},
		},
		{
			name: "a plugin that does not start",
			exts: func() map[string]*MockBasedExtension {
				return map[string]*MockBasedExtension{"a": capable(`x`), "b": nil}
			},
			launchErr:  map[string]error{"b": errBoom},
			wantMsg:    `plugin "b": boom`,
			wantClosed: []string{"a"},
		},
		{
			name: "a plugin without capabilities",
			exts: func() map[string]*MockBasedExtension {
				ext := &MockBasedExtension{}
				ext.On("Capabilities", mock.Anything).Return(nil, errBoom)
				ext.On("Close").Return(nil)
				return map[string]*MockBasedExtension{"a": ext}
			},
			wantMsg:    `plugin "a": boom`,
			wantClosed: []string{"a"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			exts := tt.exts()
			r := started(t, exts, tt.launchErr)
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
				ext.AssertNumberOfCalls(t, "Configure", tt.wantConfigures)
			}
			assert.Equal(t, tt.wantPatterns, launchedTexts(r))
		})
	}
}

func TestGrpcRegistryLaunchesConcurrently(t *testing.T) {
	// Arrange
	aStarted, bStarted := make(chan struct{}), make(chan struct{})
	launches := map[string]func() (pluginExtension, error){
		"a": func() (pluginExtension, error) {
			close(aStarted)
			return capable(`a`), await(bStarted)
		},
		"b": func() (pluginExtension, error) {
			close(bStarted)
			return capable(`b`), await(aStarted)
		},
	}
	r := &grpcRegistry{pool: newPool(t, 2), plugins: map[string]declaredPlugin{"a": {}, "b": {}},
		launcher: func(name, _ string) (pluginExtension, error) { return launches[name]() }}

	// Act
	err := r.start(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, launchedNames(r))
}

func TestGrpcRegistryLaunchedInNameOrderWhateverTheFinishOrder(t *testing.T) {
	// Arrange
	cDone, bDone := make(chan struct{}), make(chan struct{})
	launches := map[string]func() (pluginExtension, error){
		"a": func() (pluginExtension, error) { return capable(`a`), await(bDone) },
		"b": func() (pluginExtension, error) {
			defer close(bDone)
			return capable(`b`), await(cDone)
		},
		"c": func() (pluginExtension, error) {
			defer close(cDone)
			return capable(`c`), nil
		},
	}
	r := &grpcRegistry{pool: newPool(t, 3), plugins: map[string]declaredPlugin{"a": {}, "b": {}, "c": {}},
		launcher: func(name, _ string) (pluginExtension, error) { return launches[name]() }}

	// Act
	err := r.start(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, launchedNames(r))
	assert.Equal(t, []string{"a", "b", "c"}, launchedTexts(r))
}

func TestGrpcRegistryLaunchOnAPoolOfOne(t *testing.T) {
	// Arrange
	exts := map[string]*MockBasedExtension{"a": capable(`a`), "b": capable(`b`)}
	r := started(t, exts, nil)
	r.pool = newPool(t, 1)

	// Act
	err := r.start(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, launchedNames(r))
}

func TestGrpcRegistryLaunchReportsEveryFailureAndStopsWhatStarted(t *testing.T) {
	// Arrange
	ok := capable(`b`)
	r := started(t, map[string]*MockBasedExtension{"a": nil, "b": ok, "c": nil}, map[string]error{"a": errBoom, "c": errOther})

	// Act
	err := r.start(t.Context())

	// Assert
	assert.ErrorIs(t, err, errBoom)
	assert.ErrorIs(t, err, errOther)
	assert.EqualError(t, err, "plugin \"a\": boom\nplugin \"c\": other")
	ok.AssertCalled(t, "Close")
	assert.Empty(t, r.launched)
}

func launchedNames(r *grpcRegistry) []string {
	var out []string
	for _, p := range r.launched {
		out = append(out, p.name)
	}
	return out
}

func launchedTexts(r *grpcRegistry) []string {
	var out []string
	for _, p := range r.launched {
		for _, c := range p.capabilities {
			out = append(out, c.Expression.Text)
		}
	}
	return out
}

func TestGrpcRegistryStop(t *testing.T) {
	// Arrange
	a, b := &MockBasedExtension{}, &MockBasedExtension{}
	a.On("Close").Return(errBoom).Once()
	b.On("Close").Return(nil).Once()
	r := &grpcRegistry{launched: []launchedPlugin{{name: "a", ext: a}, {name: "b", ext: b}}}

	// Act
	err := r.stop(t.Context())

	// Assert
	assert.ErrorIs(t, err, errBoom)
	mock.AssertExpectationsForObjects(t, a, b)
	assert.Empty(t, r.launched)
}

func typesOf(t *testing.T, custom map[string]config.Type) runtime.Types {
	t.Helper()
	types, err := runtime.NewTypes(custom)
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
		want     []integration.Definition
		wantMsg  string
	}{
		{name: "before the plugins launch"},
		{
			name: "every launched plugin's sentence, an expectation from its plugin",
			launched: []launchedPlugin{
				{name: "deployer", capabilities: []extension.Capability{deploy}},
				{name: "registry", capabilities: []extension.Capability{exists}},
			},
			types: environment,
			want: []integration.Definition{
				{Keyword: "Then", Text: `deploy to {environment}`, Description: "Deploys.", Example: `deploy to "prod"`, Source: "deployer"},
				{Keyword: "Then", Text: `the image "{string}" should exist`, Source: "registry"},
			},
		},
		{
			name:     "a custom placeholder the configuration does not define",
			launched: []launchedPlugin{{name: "deployer", capabilities: []extension.Capability{deploy}}},
			wantMsg:  `plugin "deployer": sentence "deploy to {environment}": runtime: "deploy to {environment}": {environment} is not a type the configuration defines`,
		},
		{
			name:     "a parameter type Sauron cannot capture",
			launched: []launchedPlugin{{name: "a", capabilities: []extension.Capability{unknown}}},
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

// bindAll binds r's sentences, declared against types, as the catalog does, with a
// binder that opens and seals shared around each step, as Sauron's. It returns the
// step functions by sentence text.
func bindAll(t *testing.T, r *grpcRegistry, types runtime.Types, shared *runtime.State) map[string]any {
	t.Helper()
	definitions, err := r.Definitions(t.Context(), types)
	require.NoError(t, err)
	b := runtime.NewBinder(nil, runtime.WithStepScope(shared.Open, shared.Seal))
	bound := map[string]any{}
	for _, d := range definitions {
		stepFunc, err := b.StepFunc(d.Declaration, d.Bind(integration.Scope{Shared: shared}))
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
			shared.WithDir("/tmp/s")
			shared.Open()
			require.NoError(t, shared.SetFile("report", "report.json"))
			require.NoError(t, shared.Set("tag", "1.0"))
			require.NoError(t, shared.WithGitRef(ref))
			require.NoError(t, shared.WithWorkflow(workflow))
			shared.Seal()
			ext := &MockBasedExtension{}
			ext.On("Execute", mock.Anything, extension.Request{
				Values: extension.NewValues(map[string]any{"tag": "1.0"}), GitRef: &ref, Workflow: &workflow,
				Files:     extension.NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"}),
				Method:    "/acme.v1.Registry/ImageShouldExist",
				Arguments: []any{"x:1", "internal"},
			}).Return(tt.resp, tt.err).Once()
			r := launched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldExist")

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
	ext := &MockBasedExtension{}
	ext.On("Execute", mock.Anything, extension.Request{
		Values: extension.NewValues(map[string]any{}), Files: extension.NewFiles("", nil),
		Method:    "/acme.v1.Registry/ImageShouldExist",
		Arguments: []any{"x:1"},
	}).Return(extension.Response{}, nil).Once()
	r := launched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldExist")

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
	ext := &MockBasedExtension{}
	ext.On("Execute", mock.Anything, extension.Request{Values: extension.NewValues(map[string]any{}), Files: extension.NewFiles("", nil), Method: "/acme.v1.Registry/ImageShouldBeAtMost", Arguments: []any{
		"x:1", step.Size(1_500_000), step.Table{Header: []string{"registry"}, Rows: [][]string{{"internal"}}},
	}}).Return(extension.Response{}, nil).Once()
	r := launched("registry", ext, declaration, "/acme.v1.Registry/ImageShouldBeAtMost")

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
	r := launched("logs", &MockBasedExtension{}, declaration, "/acme.v1.Logs/Match")

	// Act
	bound := bindAll(t, r, typesOf(t, nil), runtime.NewState())
	_, err := callStep(t, bound[declaration], "(unclosed")

	// Assert
	assert.ErrorContains(t, err, `{regexp} "(unclosed"`)
}

const deployerService = "acme.deployer.v1.DeployerService"

// deployer is a plugin whose sentence takes custom placeholders, as a plugin author
// writes it: its operation takes their base values.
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
				plugins:   map[string]declaredPlugin{"deployer": {}},
				launcher:  func(string, string) (pluginExtension, error) { return client, nil },
				pool:      newPool(t, 1),
				configure: true,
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
