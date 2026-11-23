package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	file           = "/etc/sauron.yaml"
	pluginsFile    = "/etc/plugins.yaml"
	parametersFile = "/etc/parameters.yaml"
	headerOnlyFile = "/etc/header-only.yaml"
	flatFile       = "/etc/flat.yaml"
	oldVersionFile = "/etc/old-version.yaml"
	otherKindFile  = "/etc/other-kind.yaml"
	noKindFile     = "/etc/no-kind.yaml"
	strayKeyFile   = "/etc/stray-key.yaml"
	scalarSpecFile = "/etc/scalar-spec.yaml"
	typesFile      = "/etc/types.yaml"
	badTypesFile   = "/etc/bad-types.yaml"
	unknownKeyFile = "/etc/unknown-keyword.yaml"
	nullTypeFile   = "/etc/null-type.yaml"
	emptyTypeFile  = "/etc/empty-type.yaml"
	upperTypeFile  = "/etc/upper-type.yaml"
	emptyEnumFile  = "/etc/empty-enum.yaml"
	textKeysFile   = "/etc/text-keys.yaml"
	httpFile       = "/etc/http.yaml"
	registriesFile = "/etc/registries.yaml"
)

// refusedForms are the files whose spec says a value in another type than its field
// declares; each is refused, with the key path and the type expected in the error.
var refusedForms = []struct {
	name    string
	file    string
	spec    string
	wantErr string
}{
	{"a server named by its host", "/etc/refused-server-name.yaml", "http:\n  servers:\n    nexus.local:\n      url: https://nexus.local\n", `http.servers "nexus.local": a server's name holds only lower case letters, digits and _, starting with a letter, such as nexus_local`},
	{"a number for a pattern", "/etc/refused-pattern-number.yaml", "types:\n  x:\n    type: string\n    pattern: 123\n", "'types[x].pattern' expected type 'string', got unconvertible type 'int'"},
	{"a boolean for a pattern", "/etc/refused-pattern-bool.yaml", "types:\n  x:\n    type: string\n    pattern: true\n", "'types[x].pattern' expected type 'string', got unconvertible type 'bool'"},
	{"a boolean for a format", "/etc/refused-format-bool.yaml", "types:\n  x:\n    type: string\n    format: false\n", "'types[x].format' expected type 'string', got unconvertible type 'bool'"},
	{"a boolean for a description", "/etc/refused-description-bool.yaml", "types:\n  x:\n    type: string\n    description: true\n", "'types[x].description' expected type 'string', got unconvertible type 'bool'"},
	{"a boolean for a type", "/etc/refused-type-bool.yaml", "types:\n  x:\n    type: true\n", "'types[x].type' expected type 'string', got unconvertible type 'bool'"},
	{"a list for a type", "/etc/refused-type-list.yaml", "types:\n  x:\n    type: [string, integer]\n", "'types[x].type' expected type 'string', got unconvertible type '[]interface {}'"},
	{"text for an enum", "/etc/refused-enum-text.yaml", "types:\n  x:\n    type: string\n    enum: prod\n", "'types[x].enum' source data must be an array or slice, got string"},
	{"a number for an enum", "/etc/refused-enum-number.yaml", "types:\n  x:\n    type: integer\n    enum: 5\n", "'types[x].enum' source data must be an array or slice, got int"},
	{"a mapping for an enum", "/etc/refused-enum-mapping.yaml", "types:\n  x:\n    type: string\n    enum: {dev: prod}\n", "'types[x].enum' source data must be an array or slice, got map"},
	{"a boolean for examples", "/etc/refused-examples-bool.yaml", "types:\n  x:\n    type: string\n    examples: true\n", "'types[x].examples' source data must be an array or slice, got bool"},
	{"no value for an enum", "/etc/refused-enum-null.yaml", "types:\n  x:\n    type: string\n    enum:\n", "types.x.enum has no value"},
	{"no value for a minLength", "/etc/refused-minlength-null.yaml", "types:\n  x:\n    type: string\n    minLength:\n", "types.x.minlength has no value"},
	{"text for a minimum", "/etc/refused-minimum-text.yaml", "types:\n  x:\n    type: integer\n    minimum: \"3\"\n", "'types[x].minimum' expected type 'float64', got unconvertible type 'string'"},
	{"text for a minLength", "/etc/refused-minlength-text.yaml", "types:\n  x:\n    type: string\n    minLength: \"3\"\n", "'types[x].minLength' expected type 'int', got unconvertible type 'string'"},
	{"a boolean for a minimum", "/etc/refused-minimum-bool.yaml", "types:\n  x:\n    type: integer\n    minimum: true\n", "'types[x].minimum' expected type 'float64', got unconvertible type 'bool'"},
	{"a fraction for a minLength", "/etc/refused-minlength-fraction.yaml", "types:\n  x:\n    type: string\n    minLength: 2.5\n", "'types[x].minLength' 2.5 is not an integer"},
	{"text for a concurrency", "/etc/refused-concurrency-text.yaml", "execution:\n  concurrency: \"2\"\n", "'execution.concurrency' expected type 'int', got unconvertible type 'string'"},
	{"a fraction for a concurrency", "/etc/refused-concurrency-fraction.yaml", "execution:\n  concurrency: 2.5\n", "'execution.concurrency' 2.5 is not an integer"},
	{"text for a cleanup flag", "/etc/refused-enabled-text.yaml", "execution:\n  post_execution_cleanup:\n    enabled: \"false\"\n", "'execution.post_execution_cleanup.enabled' expected type 'bool', got unconvertible type 'string'"},
	{"a number for a url", "/etc/refused-url-number.yaml", "repository:\n  url: 7\n", "'repository.url' expected type 'string', got unconvertible type 'int'"},
	{"a boolean for a kind", "/etc/refused-kind-bool.yaml", "repository:\n  kind: true\n", "'repository.kind' expected type 'string', got unconvertible type 'bool'"},
	{"a number for a duration", "/etc/refused-duration-number.yaml", "execution:\n  scenario_timeout: 30\n", "'execution.scenario_timeout' expected a duration written as text, such as 30m, got 30"},
	{"a duration with an unknown unit", "/etc/refused-duration-unit.yaml", "execution:\n  scenario_timeout: 30x\n", "'execution.scenario_timeout' duration: time: unknown unit \"x\" in duration \"30x\""},
	{"a list for types", "/etc/refused-types-list.yaml", "types: [a]\n", "'types' expected type 'map[string]config.Type', got unconvertible type '[]interface {}'"},
	{"a list of mappings for types", "/etc/refused-types-mappings.yaml", "types:\n  - type: string\n", "'types' expected type 'map[string]config.Type', got unconvertible type '[]interface {}'"},
	{"a list for plugins", "/etc/refused-plugins-list.yaml", "plugins:\n  - file: f\n", "'plugins' expected type 'map[string]config.Plugin', got unconvertible type '[]interface {}'"},
	{"a list for a log", "/etc/refused-log-list.yaml", "log: [debug]\n", "'log' expected a map"},
	{"a number for a size", "/etc/refused-size-number.yaml", "archive:\n  max_extracted_size: 1024\n", "'archive.max_extracted_size' expected a size written as text, such as 1GiB, got 1024"},
	{"a size without unit", "/etc/refused-size-unit.yaml", "http:\n  download:\n    max_size: \"1024\"\n", `'http.download.max_size' "1024" is not a size`},
	{"text for a max_attempts", "/etc/refused-attempts-text.yaml", "http:\n  download:\n    max_attempts: \"3\"\n", "'http.download.max_attempts' expected type 'int', got unconvertible type 'string'"},
	{"a list for servers", "/etc/refused-servers-list.yaml", "http:\n  servers: [a]\n", "'http.servers' expected type 'map[string]config.Server', got unconvertible type '[]interface {}'"},
	{"a number for a pull_wait", "/etc/refused-pull-wait-number.yaml", "registries:\n  maven:\n    pull_wait: 60\n", "'registries.maven.pull_wait' expected a duration written as text, such as 30m, got 60"},
	{"a boolean for a provider", "/etc/refused-provider-bool.yaml", "registries:\n  container:\n    provider: true\n", "'registries.container.provider' expected type 'string', got unconvertible type 'bool'"},
	{"text for an environment", "/etc/refused-environment-text.yaml", "execution:\n  commands:\n    environment: JAVA_HOME\n", "'execution.commands.environment' source data must be an array or slice, got string"},
	{"a number for a max_output", "/etc/refused-max-output-number.yaml", "execution:\n  commands:\n    max_output: 1024\n", "'execution.commands.max_output' expected a size written as text, such as 1GiB, got 1024"},
}

const header = "apiVersion: sauron.delfimarime.github.io/v1alpha1\nkind: Configuration\n"

// newFs returns an in-memory filesystem holding the configuration files.
func newFs(t *testing.T) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	files := map[string]string{
		file: header + `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
    token: from-file
  engines:
    gitlab-ci:
      $ref: repository
      default: true
    argo-prod:
      kind: argo-workflows
      url: https://argo.local
      refParameter: git-ref
      namespace: ci
  execution:
    scenario_timeout: 20m
`,
		pluginsFile: header + `spec:
  plugins:
    Registry:
      file: registry.plugin
      settings:
        url: https://nexus.local
        authToken: t
    nexus:
      file: /opt/nexus.plugin
`,
		parametersFile: header + "spec:\n  parameters:\n    version: 1.0\n",
		headerOnlyFile: header,
		flatFile:       "execution:\n  concurrency: 2\n",
		oldVersionFile: "apiVersion: sauron.delfimarime.github.io/v1alpha0\nkind: Configuration\nspec: {}\n",
		otherKindFile:  "apiVersion: sauron.delfimarime.github.io/v1alpha1\nkind: Vocabulary\nspec: {}\n",
		noKindFile:     "apiVersion: sauron.delfimarime.github.io/v1alpha1\nspec: {}\n",
		strayKeyFile:   header + "execution:\n  concurrency: 2\n",
		scalarSpecFile: header + "spec: nope\n",
		typesFile: header + `spec:
  types:
    environment:
      type: string
      enum: [dev, prod]
      minLength: 3
      description: Where the service runs.
      examples: [dev]
    replicas:
      type: integer
      minimum: 1
      exclusiveMaximum: 10
`,
		badTypesFile: header + `spec:
  types:
    service:
      type: object
      properties:
        name: {type: string}
`,
		unknownKeyFile: header + `spec:
  types:
    replicas:
      type: string
      multipleOf: 2
`,
		nullTypeFile:  header + "spec:\n  types:\n    environment:\n",
		emptyTypeFile: header + "spec:\n  types:\n    r: {}\n",
		upperTypeFile: header + "spec:\n  types:\n    Environment:\n      type: string\n",
		textKeysFile:  header + "spec:\n  types:\n    x: {type: integer, format: a, description: b}\n    y: {type: string, pattern: a}\n",
		emptyEnumFile: header + "spec:\n  types:\n    s:\n      type: string\n      enum: []\n",
		httpFile: header + `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
  http:
    tls:
      insecure_skip_verify: true
    proxy:
      url: http://proxy.local:3128
      username: me
      no_proxy: [.local, 10.0.0.0/8]
    download:
      max_attempts: 5
      backoff: 1s
      max_size: 512MiB
      connect_timeout: 3s
      read_timeout: 7s
    servers:
      nexus:
        url: https://nexus.local/repository/
        security:
          type: basic
          username: ci
      gitlab:
        url: https://gitlab.local/api/
        security:
          type: repository
  archive:
    max_extracted_size: 1GB
    max_entries: 10
`,
		registriesFile: header + `spec:
  registries:
    maven:
      server: nexus
      pull_wait: 5m
    npm:
      server: npm_internal
      client: pnpm
    container:
      provider: podman
      pull_wait: 2m
      platform: linux/arm64
  execution:
    commands:
      environment: [JAVA_HOME]
      max_output: 2MiB
  http:
    servers:
      nexus:
        url: https://nexus.local/repository/maven-public/
        security:
          type: maven
          server: nexus-releases
      npm_internal:
        url: https://npm.local/
        security:
          type: bearer
`,
	}
	for _, f := range refusedForms {
		files[f.file] = header + "spec:\n" + indent(f.spec)
	}
	for name, content := range files {
		require.NoError(t, afero.WriteFile(fs, name, []byte(content), 0o600))
	}
	return fs
}

// indent puts every line of a spec one level under spec:.
func indent(spec string) string {
	lines := strings.SplitAfter(spec, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "")
}

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		opts    []Option
		want    func(t *testing.T, cfg Configuration)
		wantErr string
	}{
		{
			name: "defaults without a file",
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 30*time.Minute, cfg.Execution.ScenarioTimeout)
				assert.True(t, cfg.Execution.PostExecutionCleanup.Enabled)
				assert.Empty(t, cfg.EngineName, "no engine configured")
			},
		},
		{
			name: "file over defaults, unknown engine keys kept as settings",
			opts: []Option{WithFile(file)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 20*time.Minute, cfg.Execution.ScenarioTimeout)
				assert.Equal(t, Repository{Kind: KindGitLab, URL: "https://gitlab.local", Token: "from-file"}, cfg.Repository)
				assert.Equal(t, Engine{Ref: RefRepository, Default: true}, cfg.Engines["gitlab-ci"])
				assert.Equal(t, "gitlab-ci", cfg.EngineName, "the default engine")
				assert.Equal(t, Engine{Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}, cfg.Engines["argo-prod"])
			},
		},
		{
			name: "repository from the environment, over the file",
			env:  map[string]string{"SAURON_REPOSITORY_TOKEN": "from-env", "SAURON_REPOSITORY_URL": "https://other.local"},
			opts: []Option{WithFile(file)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitLab, URL: "https://other.local", Token: "from-env"}, cfg.Repository)
			},
		},
		{
			name: "repository with no file at all",
			env:  map[string]string{"SAURON_REPOSITORY_KIND": "github", "SAURON_REPOSITORY_TOKEN": "t"},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitHub, Token: "t"}, cfg.Repository)
			},
		},
		{
			name: "environment under the application's prefix over the file",
			env:  map[string]string{"SAURON_EXECUTION_SCENARIO_TIMEOUT": "45m", "SAURON_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "false"},
			opts: []Option{WithFile(file)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 45*time.Minute, cfg.Execution.ScenarioTimeout)
				assert.False(t, cfg.Execution.PostExecutionCleanup.Enabled)
			},
		},
		{
			name: "overrides over the environment",
			env:  map[string]string{"SAURON_EXECUTION_SCENARIO_TIMEOUT": "7m"},
			opts: []Option{WithOverrides("execution.scenario_timeout=9m")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 9*time.Minute, cfg.Execution.ScenarioTimeout)
			},
		},
		{
			name: "--engine over the default",
			opts: []Option{WithFile(file), WithEngine("argo-prod")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, "argo-prod", cfg.EngineName)
			},
		},
		{name: "--engine names no engine", opts: []Option{WithFile(file), WithEngine("jenkins")}, wantErr: `config: invalid: engine "jenkins" is not configured; the engines are: argo-prod, gitlab-ci`},
		{name: "two defaults", opts: []Option{WithFile(file), WithOverrides("engines.argo-prod.default=true")}, wantErr: "config: invalid: engines argo-prod, gitlab-ci are all default"},
		{
			name: "home defaults under the user's home",
			want: func(t *testing.T, cfg Configuration) {
				user, err := os.UserHomeDir()
				require.NoError(t, err)
				assert.Equal(t, filepath.Join(user, ".sauron"), cfg.Home)
				assert.Equal(t, filepath.Join(user, ".sauron", "plugin"), cfg.PluginHome())
			},
		},
		{
			name: "home from the environment",
			env:  map[string]string{"SAURON_HOME": "/opt/sauron"},
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, "/opt/sauron", cfg.Home) },
		},
		{
			name: "declared plugins, keys in lower case",
			opts: []Option{WithFile(pluginsFile), WithOverrides("plugins.nexus.settings.timeout=5s")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, map[string]Plugin{
					"registry": {File: "registry.plugin", Settings: map[string]any{"url": "https://nexus.local", "authtoken": "t"}},
					"nexus":    {File: "/opt/nexus.plugin", Settings: map[string]any{"timeout": "5s"}},
				}, cfg.Plugins)
			},
		},
		{
			name: "parameters from the environment and the flag, the flag winning",
			env:  map[string]string{"SAURON_PARAMETER_VERSION": "1.0", "SAURON_PARAMETER_ENV": "dev"},
			opts: []Option{WithParameters("version=1.2.3", "extra=a=b")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, map[string]string{"version": "1.2.3", "env": "dev", "extra": "a=b"}, cfg.Parameters)
			},
		},
		{name: "a parameter that is not name=value", opts: []Option{WithParameters("version")}, wantErr: `config: invalid: parameter "version" is not name=value`},
		{name: "a parameter name that is not a name", opts: []Option{WithParameters("my-version=1")}, wantErr: `config: invalid: parameter "my-version=1"`},
		{name: "parameters in the file", opts: []Option{WithFile(parametersFile)}, wantErr: "config: invalid: parameters belong to a run"},
		{name: "a plugin without a file", opts: []Option{WithOverrides("plugins.registry.settings.url=x")}, wantErr: `config: invalid: plugin "registry": file is required`},
		{
			name: "a header without spec is the defaults",
			opts: []Option{WithFile(headerOnlyFile)},
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, 30*time.Minute, cfg.Execution.ScenarioTimeout) },
		},
		{name: "a file without the header", opts: []Option{WithFile(flatFile)}, wantErr: `config: invalid: /etc/flat.yaml: apiVersion "" is not sauron.delfimarime.github.io/v1alpha1`},
		{name: "another apiVersion", opts: []Option{WithFile(oldVersionFile)}, wantErr: `config: invalid: /etc/old-version.yaml: apiVersion "sauron.delfimarime.github.io/v1alpha0" is not sauron.delfimarime.github.io/v1alpha1`},
		{name: "another kind", opts: []Option{WithFile(otherKindFile)}, wantErr: `config: invalid: /etc/other-kind.yaml: kind "Vocabulary" is not Configuration`},
		{name: "no kind", opts: []Option{WithFile(noKindFile)}, wantErr: `config: invalid: /etc/no-kind.yaml: kind "" is not Configuration`},
		{name: "a setting outside spec", opts: []Option{WithFile(strayKeyFile)}, wantErr: `config: invalid: /etc/stray-key.yaml: execution is not apiVersion, kind or spec: every setting goes under spec`},
		{name: "spec that is not a mapping", opts: []Option{WithFile(scalarSpecFile)}, wantErr: "config: invalid: /etc/scalar-spec.yaml: spec is not a mapping"},
		{
			name: "environment and overrides keep their paths, with no spec level",
			env:  map[string]string{"SAURON_EXECUTION_CONCURRENCY": "3"},
			opts: []Option{WithFile(file), WithOverrides("log.level=debug")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 3, cfg.Execution.Concurrency)
				assert.Equal(t, "debug", cfg.Log.Level)
			},
		},
		{
			name: "custom types, keywords in camel case",
			opts: []Option{WithFile(typesFile), WithOverrides("types.replicas.maximum=5")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, map[string]Type{
					"environment": {Type: TypeString, Enum: []any{"dev", "prod"}, MinLength: new(3), Description: "Where the service runs.", Examples: []any{"dev"}},
					"replicas":    {Type: TypeInteger, Minimum: new(1.0), Maximum: new(5.0), ExclusiveMaximum: new(10.0)},
				}, cfg.Types)
			},
		},
		{name: "a custom type that is an object", opts: []Option{WithFile(badTypesFile)}, wantErr: `config: invalid: type "service": type "object" is not string, integer, number or boolean`},
		{name: "a custom type with an unknown keyword, named in lower case", opts: []Option{WithFile(unknownKeyFile)}, wantErr: `config: invalid: type "replicas": unknown keywords multipleof`},
		{
			name: "text where a list goes, as --set gives it",
			opts: []Option{WithFile(typesFile), WithOverrides("types.environment.enum=dev,prod,test")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, []any{"dev", "prod", "test"}, cfg.Types["environment"].Enum)
			},
		},
		{
			name: "numbers as text, from the overrides",
			opts: []Option{WithFile(typesFile), WithOverrides("types.replicas.minimum=3", "types.environment.minlength=2", "execution.concurrency=2")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, new(3.0), cfg.Types["replicas"].Minimum)
				assert.Equal(t, new(2), cfg.Types["environment"].MinLength)
				assert.Equal(t, 2, cfg.Execution.Concurrency)
			},
		},
		{
			name: "numbers, booleans and durations as text, from the environment",
			env: map[string]string{
				"SAURON_TYPES_REPLICAS_MINIMUM": "3", "SAURON_TYPES_ENVIRONMENT_MINLENGTH": "2",
				"SAURON_EXECUTION_CONCURRENCY": "2", "SAURON_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "false",
				"SAURON_EXECUTION_SCENARIO_TIMEOUT": "5m",
			},
			opts: []Option{WithFile(typesFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, new(3.0), cfg.Types["replicas"].Minimum)
				assert.Equal(t, new(2), cfg.Types["environment"].MinLength)
				assert.Equal(t, 2, cfg.Execution.Concurrency)
				assert.False(t, cfg.Execution.PostExecutionCleanup.Enabled)
				assert.Equal(t, 5*time.Minute, cfg.Execution.ScenarioTimeout)
			},
		},
		{
			name: "text keywords as text, from the overrides",
			opts: []Option{WithFile(typesFile), WithOverrides("types.x.type=string", "types.x.pattern=123", "types.x.format=false", "types.x.description=true")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Type{Type: TypeString, Pattern: "123", Format: "false", Description: "true"}, cfg.Types["x"])
			},
		},
		{
			name: "text keywords as text, from the environment",
			env:  map[string]string{"SAURON_TYPES_X_TYPE": "string", "SAURON_TYPES_X_FORMAT": "false", "SAURON_TYPES_X_DESCRIPTION": "true", "SAURON_TYPES_Y_PATTERN": "123"},
			opts: []Option{WithFile(textKeysFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Type{Type: TypeString, Format: "false", Description: "true"}, cfg.Types["x"])
				assert.Equal(t, Type{Type: TypeString, Pattern: "123"}, cfg.Types["y"])
			},
		},
		{name: "an empty enum", opts: []Option{WithFile(emptyEnumFile)}, wantErr: `config: invalid: type "s": enum is empty: it leaves no value`},
		{name: "a custom type without a definition", opts: []Option{WithFile(nullTypeFile)}, wantErr: `config: invalid: /etc/null-type.yaml: type "environment" has no definition`},
		{name: "a custom type with an empty definition", opts: []Option{WithFile(emptyTypeFile)}, wantErr: `config: invalid: /etc/empty-type.yaml: type "r" has no definition`},
		{
			name: "custom type names in lower case, as every key",
			opts: []Option{WithFile(upperTypeFile), WithOverrides("types.Replicas.type=integer")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, map[string]Type{"environment": {Type: TypeString}, "replicas": {Type: TypeInteger}}, cfg.Types)
			},
		},
		{name: "missing file", opts: []Option{WithFile("/absent.yaml")}, wantErr: "config: read /absent.yaml"},
		{name: "override without '='", opts: []Option{WithOverrides("execution.scenario_timeout")}, wantErr: `config: override "execution.scenario_timeout" is not key=value`},
		{name: "override without key", opts: []Option{WithOverrides("=5m")}, wantErr: `config: override "=5m" is not key=value`},
		{name: "text that is no integer, from the overrides", opts: []Option{WithOverrides("execution.concurrency=many")}, wantErr: "'execution.concurrency' cannot parse value as 'int'"},
		{name: "text that is no integer in a type, from the overrides", opts: []Option{WithFile(typesFile), WithOverrides("types.x.minlength=abc")}, wantErr: "'types[x].minLength' cannot parse value as 'int'"},
		{name: "text that is no number in a type, from the overrides", opts: []Option{WithFile(typesFile), WithOverrides("types.replicas.minimum=low")}, wantErr: "'types[replicas].minimum' cannot parse value as 'float64'"},
		{
			name:    "text that is no integer, from the environment",
			env:     map[string]string{"SAURON_EXECUTION_CONCURRENCY": "many"},
			wantErr: "'execution.concurrency' cannot parse value as 'int'",
		},
		{
			name:    "text that is no integer in a type, from the environment",
			env:     map[string]string{"SAURON_TYPES_ENVIRONMENT_MINLENGTH": "abc"},
			opts:    []Option{WithFile(typesFile)},
			wantErr: "'types[environment].minLength' cannot parse value as 'int'",
		},
		{
			name:    "text that is no boolean, from the environment",
			env:     map[string]string{"SAURON_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "maybe"},
			wantErr: "'execution.post_execution_cleanup.enabled' cannot parse value as 'bool'",
		},
		{
			name: "a repository without token loads: credentials are a command's requirement",
			opts: []Option{WithOverrides("repository.kind=gitlab", "repository.url=https://gitlab.local")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitLab, URL: "https://gitlab.local"}, cfg.Repository)
			},
		},
		{
			name: "http and archive defaults",
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, HTTP{Proxy: Proxy{NoProxy: []string{}}, Download: Download{MaxAttempts: 3, Backoff: 2 * time.Second, MaxSize: 1 << 30, ConnectTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second}}, cfg.HTTP)
				assert.Equal(t, Archive{MaxExtractedSize: 2 << 30, MaxEntries: 100000}, cfg.Archive)
			},
		},
		{
			name: "http and archive from the file",
			opts: []Option{WithFile(httpFile), WithOverrides("http.servers.nexus.security.password=p")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, HTTP{
					TLS:      TLS{InsecureSkipVerify: true},
					Proxy:    Proxy{URL: "http://proxy.local:3128", Username: "me", NoProxy: []string{".local", "10.0.0.0/8"}},
					Download: Download{MaxAttempts: 5, Backoff: time.Second, MaxSize: 512 << 20, ConnectTimeout: 3 * time.Second, ReadTimeout: 7 * time.Second},
					Servers: map[string]Server{
						"nexus":  {URL: "https://nexus.local/repository/", Security: Security{Type: SecurityBasic, Username: "ci", Password: "p"}},
						"gitlab": {URL: "https://gitlab.local/api/", Security: Security{Type: SecurityRepository}},
					},
				}, cfg.HTTP)
				assert.Equal(t, Archive{MaxExtractedSize: 1_000_000_000, MaxEntries: 10}, cfg.Archive)
			},
		},
		{
			name: "http and archive from the environment, a declared server's secret included",
			env: map[string]string{
				"SAURON_HTTP_PROXY_PASSWORD": "pw", "SAURON_HTTP_PROXY_NO_PROXY": "a.local,b.local",
				"SAURON_HTTP_DOWNLOAD_MAX_SIZE": "2GB", "SAURON_HTTP_DOWNLOAD_BACKOFF": "5s", "SAURON_HTTP_DOWNLOAD_MAX_ATTEMPTS": "1",
				"SAURON_HTTP_SERVERS_NEXUS_SECURITY_PASSWORD": "from-env", "SAURON_ARCHIVE_MAX_EXTRACTED_SIZE": "3KiB",
			},
			opts: []Option{WithFile(httpFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Proxy{URL: "http://proxy.local:3128", Username: "me", Password: "pw", NoProxy: []string{"a.local", "b.local"}}, cfg.HTTP.Proxy)
				assert.Equal(t, Size(2_000_000_000), cfg.HTTP.Download.MaxSize)
				assert.Equal(t, 5*time.Second, cfg.HTTP.Download.Backoff)
				assert.Equal(t, 1, cfg.HTTP.Download.MaxAttempts)
				assert.Equal(t, "from-env", cfg.HTTP.Servers["nexus"].Security.Password)
				assert.Equal(t, Size(3<<10), cfg.Archive.MaxExtractedSize)
			},
		},
		{
			name: "a server's secret from the environment reaches no undeclared server",
			env:  map[string]string{"SAURON_HTTP_SERVERS_OTHER_SECURITY_TOKEN": "t"},
			opts: []Option{WithFile(httpFile), WithOverrides("http.servers.nexus.security.password=p")},
			want: func(t *testing.T, cfg Configuration) {
				assert.NotContains(t, cfg.HTTP.Servers, "other")
			},
		},
		{
			name: "a server missing its secret loads: the secret is a credential, required only by run",
			opts: []Option{WithFile(httpFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Empty(t, cfg.HTTP.Servers["nexus"].Security.Password)
			},
		},
		{name: "a size that is no size, from the environment", env: map[string]string{"SAURON_HTTP_DOWNLOAD_MAX_SIZE": "big"}, wantErr: `'http.download.max_size' "big" is not a size`},
		{name: "no attempt, from the overrides", opts: []Option{WithOverrides("http.download.max_attempts=0")}, wantErr: "config: invalid: http.download.max_attempts 0: at least 1"},
		{name: "a CA file that is not there", opts: []Option{WithOverrides("http.tls.ca_file=/absent.pem")}, wantErr: `config: invalid: http.tls.ca_file "/absent.pem"`},
		{
			name: "registries and commands defaults",
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Registries{
					Maven:     Registry{PullWait: time.Minute},
					Npm:       NpmRegistry{Registry: Registry{PullWait: time.Minute}, Client: ClientAuto},
					Container: ContainerRegistry{Provider: ProviderDocker, PullWait: time.Minute, Platform: "linux/" + runtime.GOARCH},
				}, cfg.Registries)
				assert.Equal(t, Commands{Environment: []string{}, MaxOutput: 1 << 20}, cfg.Execution.Commands)
			},
		},
		{
			name: "registries and commands from the file",
			opts: []Option{WithFile(registriesFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Registries{
					Maven:     Registry{Server: "nexus", PullWait: 5 * time.Minute},
					Npm:       NpmRegistry{Registry: Registry{Server: "npm_internal", PullWait: time.Minute}, Client: ClientPnpm},
					Container: ContainerRegistry{Provider: ProviderPodman, PullWait: 2 * time.Minute, Platform: "linux/arm64"},
				}, cfg.Registries)
				assert.Equal(t, Commands{Environment: []string{"JAVA_HOME"}, MaxOutput: 2 << 20}, cfg.Execution.Commands)
				assert.Equal(t, Security{Type: SecurityMaven, Server: "nexus-releases"}, cfg.HTTP.Servers["nexus"].Security)
			},
		},
		{
			name: "registries and commands from the environment",
			env: map[string]string{
				"SAURON_REGISTRIES_MAVEN_PULL_WAIT": "10m", "SAURON_REGISTRIES_CONTAINER_PROVIDER": "podman",
				"SAURON_EXECUTION_COMMANDS_ENVIRONMENT": "JAVA_HOME,M2_HOME", "SAURON_EXECUTION_COMMANDS_MAX_OUTPUT": "4KiB",
				"SAURON_HTTP_SERVERS_NEXUS_SECURITY_SERVER": "central-mirror",
			},
			opts: []Option{WithFile(registriesFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 10*time.Minute, cfg.Registries.Maven.PullWait)
				assert.Equal(t, ProviderPodman, cfg.Registries.Container.Provider)
				assert.Equal(t, Commands{Environment: []string{"JAVA_HOME", "M2_HOME"}, MaxOutput: 4 << 10}, cfg.Execution.Commands)
				assert.Equal(t, "central-mirror", cfg.HTTP.Servers["nexus"].Security.Server)
			},
		},
		{
			name: "registries and commands from the overrides",
			opts: []Option{WithOverrides("registries.npm.pull_wait=0s", "registries.container.platform=linux/amd64", "execution.commands.environment=JAVA_HOME")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, time.Duration(0), cfg.Registries.Npm.PullWait)
				assert.Equal(t, "linux/amd64", cfg.Registries.Container.Platform)
				assert.Equal(t, []string{"JAVA_HOME"}, cfg.Execution.Commands.Environment)
			},
		},
		{name: "a registry server not declared", opts: []Option{WithOverrides("registries.maven.server=nexus")}, wantErr: `config: invalid: registries.maven.server "nexus": not a server of http.servers`},
		{name: "the npm client from the environment", env: map[string]string{"SAURON_REGISTRIES_NPM_CLIENT": "yarn"}, want: func(t *testing.T, cfg Configuration) {
			assert.Equal(t, ClientYarn, cfg.Registries.Npm.Client)
		}},
		{name: "another npm client", opts: []Option{WithOverrides("registries.npm.client=bun")}, wantErr: `config: invalid: registries.npm.client "bun" is not auto, npm, pnpm or yarn`},
		{name: "another container provider", opts: []Option{WithOverrides("registries.container.provider=nerdctl")}, wantErr: `config: invalid: registries.container.provider "nerdctl" is not docker or podman`},
		{name: "a variable of Sauron's own passed to commands", opts: []Option{WithOverrides("execution.commands.environment=SAURON_REPOSITORY_TOKEN")}, wantErr: `config: invalid: execution.commands.environment "SAURON_REPOSITORY_TOKEN": a SAURON_ variable is never passed to a command`},
		{name: "a maven server with no settings.xml id", opts: []Option{WithFile(registriesFile), WithOverrides("http.servers.nexus.security.server=")}, wantErr: `config: invalid: http.servers "nexus": security maven needs server`},
		{name: "a malformed engine", opts: []Option{WithFile(file), WithOverrides("engines.argo-prod.refParameter=")}, wantErr: `config: invalid: engine "argo-prod": refParameter is required`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			fs := newFs(t)

			// Act
			cfg, err := Load(fs, "SAURON", tt.opts...)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.want(t, cfg)
		})
	}
}

func TestLoadRefusesWrongTypes(t *testing.T) {
	for _, tt := range refusedForms {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fs := newFs(t)

			// Act
			_, err := Load(fs, "SAURON", WithFile(tt.file))

			// Assert
			require.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.file)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}
