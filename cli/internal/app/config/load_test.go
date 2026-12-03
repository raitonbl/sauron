package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	configFile     = "sauron.yaml"
	pluginsFile    = "plugins.yaml"
	parametersFile = "parameters.yaml"
	headerOnlyFile = "header-only.yaml"
	flatFile       = "flat.yaml"
	oldVersionFile = "old-version.yaml"
	otherKindFile  = "other-kind.yaml"
	noKindFile     = "no-kind.yaml"
	strayKeyFile   = "stray-key.yaml"
	scalarSpecFile = "scalar-spec.yaml"
	typesFile      = "types.yaml"
	badTypesFile   = "bad-types.yaml"
	unknownKeyFile = "unknown-keyword.yaml"
	nullTypeFile   = "null-type.yaml"
	emptyTypeFile  = "empty-type.yaml"
	upperTypeFile  = "upper-type.yaml"
	emptyEnumFile  = "empty-enum.yaml"
	textKeysFile   = "text-keys.yaml"
	httpFile       = "http.yaml"
	registriesFile = "registries.yaml"
	limitsFile     = "limits.yaml"
	removedKeyFile = "removed-key.yaml"
	removedArgoKey = "removed-argo-key.yaml"
	removedRefKey  = "removed-ref-key.yaml"
	extraKeysFile  = "extra-keys.yaml"
)

var defaultRetry = Retry{MaxAttempts: 3, Backoff: 2 * time.Second}

const engineSpec = `  engines:
    gitlab-ci:
      $ref: repository
    argo-prod:
      kind: argo-workflows
      url: https://argo.local
      refParameter: git-ref
      namespace: ci
`

// Each is refused with the key path and the type expected in the error.
var wrongTypeSpecs = []struct {
	name    string
	file    string
	spec    string
	wantMsg string
}{
	{"a server named by its host", "refused-server-name.yaml", "http:\n  servers:\n    nexus.local:\n      url: https://nexus.local\n", `http.servers "nexus.local": a server's name holds only lower case letters, digits and _, starting with a letter, such as nexus_local`},
	{"a number for a pattern", "refused-pattern-number.yaml", "types:\n  x:\n    type: string\n    pattern: 123\n", "'types[x].pattern' expected type 'string', got unconvertible type 'int'"},
	{"a boolean for a pattern", "refused-pattern-bool.yaml", "types:\n  x:\n    type: string\n    pattern: true\n", "'types[x].pattern' expected type 'string', got unconvertible type 'bool'"},
	{"a boolean for a format", "refused-format-bool.yaml", "types:\n  x:\n    type: string\n    format: false\n", "'types[x].format' expected type 'string', got unconvertible type 'bool'"},
	{"a boolean for a description", "refused-description-bool.yaml", "types:\n  x:\n    type: string\n    description: true\n", "'types[x].description' expected type 'string', got unconvertible type 'bool'"},
	{"a boolean for a type", "refused-type-bool.yaml", "types:\n  x:\n    type: true\n", "'types[x].type' expected type 'string', got unconvertible type 'bool'"},
	{"a list for a type", "refused-type-list.yaml", "types:\n  x:\n    type: [string, integer]\n", "'types[x].type' expected type 'string', got unconvertible type '[]interface {}'"},
	{"text for an enum", "refused-enum-text.yaml", "types:\n  x:\n    type: string\n    enum: prod\n", "'types[x].enum' source data must be an array or slice, got string"},
	{"a number for an enum", "refused-enum-number.yaml", "types:\n  x:\n    type: integer\n    enum: 5\n", "'types[x].enum' source data must be an array or slice, got int"},
	{"a mapping for an enum", "refused-enum-mapping.yaml", "types:\n  x:\n    type: string\n    enum: {dev: prod}\n", "'types[x].enum' source data must be an array or slice, got map"},
	{"a boolean for examples", "refused-examples-bool.yaml", "types:\n  x:\n    type: string\n    examples: true\n", "'types[x].examples' source data must be an array or slice, got bool"},
	{"no value for an enum", "refused-enum-null.yaml", "types:\n  x:\n    type: string\n    enum:\n", "types.x.enum has no value"},
	{"no value for a minLength", "refused-minlength-null.yaml", "types:\n  x:\n    type: string\n    minLength:\n", "types.x.minlength has no value"},
	{"text for a minimum", "refused-minimum-text.yaml", "types:\n  x:\n    type: integer\n    minimum: \"3\"\n", "'types[x].minimum' expected type 'float64', got unconvertible type 'string'"},
	{"text for a minLength", "refused-minlength-text.yaml", "types:\n  x:\n    type: string\n    minLength: \"3\"\n", "'types[x].minLength' expected type 'int', got unconvertible type 'string'"},
	{"a boolean for a minimum", "refused-minimum-bool.yaml", "types:\n  x:\n    type: integer\n    minimum: true\n", "'types[x].minimum' expected type 'float64', got unconvertible type 'bool'"},
	{"a fraction for a minLength", "refused-minlength-fraction.yaml", "types:\n  x:\n    type: string\n    minLength: 2.5\n", "'types[x].minLength' 2.5 is not an integer"},
	{"text for a max_entries", "refused-max-entries-text.yaml", "archive:\n  max_entries: \"2\"\n", "'archive.max_entries' expected type 'int', got unconvertible type 'string'"},
	{"a fraction for a max_entries", "refused-max-entries-fraction.yaml", "archive:\n  max_entries: 2.5\n", "'archive.max_entries' 2.5 is not an integer"},
	{"text for a cleanup flag", "refused-enabled-text.yaml", "execution:\n  post_execution_cleanup:\n    enabled: \"false\"\n", "'execution.post_execution_cleanup.enabled' expected type 'bool', got unconvertible type 'string'"},
	{"a number for a url", "refused-url-number.yaml", "repository:\n  url: 7\n", "'repository.url' expected type 'string', got unconvertible type 'int'"},
	{"a boolean for a kind", "refused-kind-bool.yaml", "repository:\n  kind: true\n", "'repository.kind' expected type 'string', got unconvertible type 'bool'"},
	{"a number for a duration", "refused-duration-number.yaml", "execution:\n  scenario_timeout: 30\n", "'execution.scenario_timeout' expected a duration written as text, such as 30m, got 30"},
	{"a duration with an unknown unit", "refused-duration-unit.yaml", "execution:\n  scenario_timeout: 30x\n", "'execution.scenario_timeout' duration: time: unknown unit \"x\" in duration \"30x\""},
	{"a list for types", "refused-types-list.yaml", "types: [a]\n", "'types' expected type 'map[string]config.Type', got unconvertible type '[]interface {}'"},
	{"a list of mappings for types", "refused-types-mappings.yaml", "types:\n  - type: string\n", "'types' expected type 'map[string]config.Type', got unconvertible type '[]interface {}'"},
	{"a list for plugins", "refused-plugins-list.yaml", "plugins:\n  - file: f\n", "'plugins' expected type 'map[string]config.Plugin', got unconvertible type '[]interface {}'"},
	{"a list for a log", "refused-log-list.yaml", "log: [debug]\n", "'log' expected a map"},
	{"a number for a size", "refused-size-number.yaml", "archive:\n  max_extracted_size: 1024\n", "'archive.max_extracted_size' expected a size written as text, such as 1GiB, got 1024"},
	{"a size without unit", "refused-size-unit.yaml", "http:\n  download:\n    max_size: \"1024\"\n", `'http.download.max_size' "1024" is not a size`},
	{"text for a max_attempts", "refused-attempts-text.yaml", "http:\n  download:\n    max_attempts: \"3\"\n", "'http.download.max_attempts' expected type 'int', got unconvertible type 'string'"},
	{"a list for servers", "refused-servers-list.yaml", "http:\n  servers: [a]\n", "'http.servers' expected type 'map[string]config.Server', got unconvertible type '[]interface {}'"},
	{"a number for a pull_wait", "refused-pull-wait-number.yaml", "registries:\n  maven:\n    pull_wait: 60\n", "'registries.maven.pull_wait' expected a duration written as text, such as 30m, got 60"},
	{"a boolean for a provider", "refused-provider-bool.yaml", "registries:\n  container:\n    provider: true\n", "'registries.container.provider' expected type 'string', got unconvertible type 'bool'"},
	{"text for an environment", "refused-environment-text.yaml", "execution:\n  commands:\n    environment: JAVA_HOME\n", "'execution.commands.environment' source data must be an array or slice, got string"},
	{"a number for a max_output", "refused-max-output-number.yaml", "execution:\n  commands:\n    max_output: 1024\n", "'execution.commands.max_output' expected a size written as text, such as 1GiB, got 1024"},
}

const defaultCommitMessage = "test(sauron): change made by sauron-cli execution {{ .Execution.Name }} ({{ .Execution.ID }})"

const header = "apiVersion: sauron.raitonbl.github.io/v1\nkind: Configuration\n"

func writeConfigurationFiles(t *testing.T) string {
	t.Helper()
	files := map[string]string{
		configFile: header + `spec:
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
		extraKeysFile:  header + "spec:\n  timeout: 5m\n  execution:\n    timeout: 5m\n",
		headerOnlyFile: header,
		flatFile:       "execution:\n  scenario_timeout: 5m\n",
		oldVersionFile: "apiVersion: sauron.raitonbl.github.io/v0\nkind: Configuration\nspec: {}\n",
		otherKindFile:  "apiVersion: sauron.raitonbl.github.io/v1\nkind: Vocabulary\nspec: {}\n",
		noKindFile:     "apiVersion: sauron.raitonbl.github.io/v1\nspec: {}\n",
		strayKeyFile:   header + "execution:\n  scenario_timeout: 5m\n",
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
    max_saved_entry_size: 2KiB
`,
		limitsFile: header + `spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
` + engineSpec + `  execution:
    logs:
      max_size: 8MiB
    poll:
      initial: 500ms
      max: 2s
`,
		removedKeyFile: header + "spec:\n  execution:\n    concurrency: 2\n",
		removedArgoKey: header + "spec:\n  repository:\n    kind: gitlab\n    url: https://gitlab.local\n" + engineSpec + "      concurrency: 1\n",
		removedRefKey:  header + "spec:\n  repository:\n    kind: gitlab\n    url: https://gitlab.local\n  engines:\n    ci:\n      $ref: repository\n      concurrency: 1\n",
		registriesFile: header + `spec:
  registries:
    maven:
      server: nexus
      pull_wait: 5m
      max_attempts: 5
      backoff: 1s
    npm:
      server: npm_internal
      client: pnpm
    container:
      provider: podman
      pull_wait: 2m
      platform: linux/arm64
      max_attempts: 2
      backoff: 500ms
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
	for _, f := range wrongTypeSpecs {
		files[f.file] = header + "spec:\n" + underSpec(f.spec)
	}
	return writeFiles(t, files)
}

func underSpec(spec string) string {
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
		wantMsg string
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
			opts: []Option{WithFile(configFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 20*time.Minute, cfg.Execution.ScenarioTimeout)
				assert.Equal(t, Repository{Kind: KindGitLab, URL: "https://gitlab.local", Token: "from-file", CommitMessage: defaultCommitMessage}, cfg.Repository)
				assert.Equal(t, Engine{Ref: RefRepository, Default: true}, cfg.Engines["gitlab-ci"])
				assert.Equal(t, "gitlab-ci", cfg.EngineName, "the default engine")
				assert.Equal(t, Engine{Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", GitRefParameter: "git-ref"}, cfg.Engines["argo-prod"])
			},
		},
		{
			name: "repository from the environment, over the file",
			env:  map[string]string{"SAURON_REPOSITORY_TOKEN": "from-env", "SAURON_REPOSITORY_URL": "https://other.local"},
			opts: []Option{WithFile(configFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitLab, URL: "https://other.local", Token: "from-env", CommitMessage: defaultCommitMessage}, cfg.Repository)
			},
		},
		{
			name: "repository with no file at all",
			env:  map[string]string{"SAURON_REPOSITORY_KIND": "github", "SAURON_REPOSITORY_TOKEN": "t"},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitHub, Token: "t", CommitMessage: defaultCommitMessage}, cfg.Repository)
			},
		},
		{
			name: "environment under the application's prefix over the file",
			env:  map[string]string{"SAURON_EXECUTION_SCENARIO_TIMEOUT": "45m", "SAURON_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "false"},
			opts: []Option{WithFile(configFile)},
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
			opts: []Option{WithFile(configFile), WithEngine("argo-prod")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, "argo-prod", cfg.EngineName)
			},
		},
		{name: "--engine names no engine", opts: []Option{WithFile(configFile), WithEngine("jenkins")}, wantMsg: `config: invalid: engine "jenkins" is not configured; the engines are: argo-prod, gitlab-ci`},
		{name: "two defaults", opts: []Option{WithFile(configFile), WithOverrides("engines.argo-prod.default=true")}, wantMsg: "config: invalid: engines argo-prod, gitlab-ci are all default"},
		{
			name: "home defaults under the user's home",
			env:  map[string]string{"SAURON_HOME": ""},
			want: func(t *testing.T, cfg Configuration) {
				user, err := os.UserHomeDir()
				require.NoError(t, err)
				assert.Equal(t, filepath.Join(user, ".sauron"), cfg.Home)
				assert.Equal(t, filepath.Join(user, ".sauron", "plugin"), cfg.PluginHome())
			},
		},
		{
			name: "the host's files, resolved at load",
			env:  map[string]string{"NETRC": "/etc/netrc", "MAVEN_SETTINGS": "~/m2.xml"},
			want: func(t *testing.T, cfg Configuration) {
				user, err := os.UserHomeDir()
				require.NoError(t, err)
				assert.Equal(t, "/etc/netrc", cfg.HostFiles.Netrc)
				assert.Equal(t, filepath.Join(user, "m2.xml"), cfg.HostFiles.MavenSettings)
				assert.Equal(t, filepath.Join(user, ".yarnrc"), cfg.HostFiles.Yarnrc)
			},
		},
		{
			name: "no home directory is no host file, not a failure",
			env:  map[string]string{"HOME": "", "SAURON_HOME": "/opt/sauron"},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, HostFiles{}, cfg.HostFiles)
				assert.Equal(t, "/opt/sauron", cfg.Home)
			},
		},
		{
			name:    "a relative home is refused",
			env:     map[string]string{"SAURON_HOME": "state"},
			wantMsg: `config: invalid: SAURON_HOME "state": not an absolute path or one under ~/`,
		},
		{
			name: "home from the environment, ~ expanded",
			env:  map[string]string{"SAURON_HOME": "~/sauron-x"},
			want: func(t *testing.T, cfg Configuration) {
				user, err := os.UserHomeDir()
				require.NoError(t, err)
				assert.Equal(t, filepath.Join(user, "sauron-x"), cfg.Home)
			},
		},
		{name: "home is no key", opts: []Option{WithOverrides("home=/srv/x")}, wantMsg: "config: invalid: unknown keys home"},
		{name: "the work directory is no key", opts: []Option{WithOverrides("web.work_directory=/srv/x")}, wantMsg: "config: invalid: unknown keys web.work_directory"},
		{
			name: "the work directory variable is not read",
			env:  map[string]string{"SAURON_WEB_WORK_DIRECTORY": "/srv/x"},
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, 10, cfg.Web.ExecutionCache.NumberOfRecords) },
		},
		{name: "the execution cache defaults", want: func(t *testing.T, cfg Configuration) {
			assert.Equal(t, ExecutionCache{NumberOfRecords: 10, MaximumDuration: 72 * time.Hour}, cfg.Web.ExecutionCache)
		}},
		{
			name: "the execution cache from the environment",
			env:  map[string]string{"SAURON_WEB_EXECUTION_CACHE_NUMBER_OF_RECORDS": "3", "SAURON_WEB_EXECUTION_CACHE_MAXIMUM_DURATION": "1h"},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, ExecutionCache{NumberOfRecords: 3, MaximumDuration: time.Hour}, cfg.Web.ExecutionCache)
			},
		},
		{name: "no record kept", opts: []Option{WithOverrides("web.execution_cache.number_of_records=0")}, wantMsg: "config: invalid: web.execution_cache.number_of_records 0: must be at least 1"},
		{name: "no duration kept", opts: []Option{WithOverrides("web.execution_cache.maximum_duration=0s")}, wantMsg: "config: invalid: web.execution_cache.maximum_duration 0s: must be positive"},
		{name: "the web port defaults to 7878", want: func(t *testing.T, cfg Configuration) { assert.Equal(t, 7878, cfg.Web.Port) }},
		{
			name: "the web port from the environment",
			env:  map[string]string{"SAURON_WEB_PORT": "7880"},
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, 7880, cfg.Web.Port) },
		},
		{name: "web port 0", opts: []Option{WithOverrides("web.port=0")}, wantMsg: "config: invalid: web.port 0: must be between 1 and 65535"},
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
		{
			name: "plugin variables from the environment, by their full name, never a value of viper's or go-plugin's",
			env: map[string]string{
				"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token", "SAURON_PLUGIN_GONE_X": "", "SAURON_PLUGIN_": "x",
				"SAURON_PLUGINS_VAULT_SETTINGS_URL": "x", "SAURON_PLUGIN": "sauron",
			},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, map[string]string{"SAURON_PLUGIN_VAULT_AUTH_TOKEN": "s3cret-token", "SAURON_PLUGIN_GONE_X": ""}, cfg.PluginEnvironment)
			},
		},
		{name: "a parameter that is not name=value", opts: []Option{WithParameters("version")}, wantMsg: `config: invalid: parameter "version" is not name=value`},
		{name: "a parameter name that is not a name", opts: []Option{WithParameters("my-version=1")}, wantMsg: `config: invalid: parameter "my-version=1"`},
		{name: "parameters in the file", opts: []Option{WithFile(parametersFile)}, wantMsg: "config: invalid: parameters belong to a run"},
		{name: "a plugin without a file", opts: []Option{WithOverrides("plugins.registry.settings.url=x")}, wantMsg: `config: invalid: plugin "registry": file is required`},
		{
			name: "a header without spec is the defaults",
			opts: []Option{WithFile(headerOnlyFile)},
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, 30*time.Minute, cfg.Execution.ScenarioTimeout) },
		},
		{name: "a file without the header", opts: []Option{WithFile(flatFile)}, wantMsg: `config: invalid: flat.yaml: apiVersion "" is not sauron.raitonbl.github.io/v1`},
		{name: "another apiVersion", opts: []Option{WithFile(oldVersionFile)}, wantMsg: `config: invalid: old-version.yaml: apiVersion "sauron.raitonbl.github.io/v0" is not sauron.raitonbl.github.io/v1`},
		{name: "another kind", opts: []Option{WithFile(otherKindFile)}, wantMsg: `config: invalid: other-kind.yaml: kind "Vocabulary" is not Configuration`},
		{name: "no kind", opts: []Option{WithFile(noKindFile)}, wantMsg: `config: invalid: no-kind.yaml: kind "" is not Configuration`},
		{name: "a setting outside spec", opts: []Option{WithFile(strayKeyFile)}, wantMsg: `config: invalid: stray-key.yaml: execution is not apiVersion, kind or spec: every setting goes under spec`},
		{name: "spec that is not a mapping", opts: []Option{WithFile(scalarSpecFile)}, wantMsg: "config: invalid: scalar-spec.yaml: spec is not a mapping"},
		{
			name: "environment and overrides keep their paths, with no spec level",
			env:  map[string]string{"SAURON_ARCHIVE_MAX_ENTRIES": "3"},
			opts: []Option{WithFile(configFile), WithOverrides("log.level=debug")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 3, cfg.Archive.MaxEntries)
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
		{name: "a custom type that is an object", opts: []Option{WithFile(badTypesFile)}, wantMsg: `config: invalid: type "service": type "object" is not string, integer, number or boolean`},
		{name: "a custom type with an unknown keyword, named in lower case", opts: []Option{WithFile(unknownKeyFile)}, wantMsg: `config: invalid: type "replicas": unknown keywords multipleof`},
		{
			name: "text where a list goes, as --set gives it",
			opts: []Option{WithFile(typesFile), WithOverrides("types.environment.enum=dev,prod,test")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, []any{"dev", "prod", "test"}, cfg.Types["environment"].Enum)
			},
		},
		{
			name: "numbers as text, from the overrides",
			opts: []Option{WithFile(typesFile), WithOverrides("types.replicas.minimum=3", "types.environment.minlength=2", "archive.max_entries=2")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, new(3.0), cfg.Types["replicas"].Minimum)
				assert.Equal(t, new(2), cfg.Types["environment"].MinLength)
				assert.Equal(t, 2, cfg.Archive.MaxEntries)
			},
		},
		{
			name: "numbers, booleans and durations as text, from the environment",
			env: map[string]string{
				"SAURON_TYPES_REPLICAS_MINIMUM": "3", "SAURON_TYPES_ENVIRONMENT_MINLENGTH": "2",
				"SAURON_ARCHIVE_MAX_ENTRIES": "2", "SAURON_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "false",
				"SAURON_EXECUTION_SCENARIO_TIMEOUT": "5m",
			},
			opts: []Option{WithFile(typesFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, new(3.0), cfg.Types["replicas"].Minimum)
				assert.Equal(t, new(2), cfg.Types["environment"].MinLength)
				assert.Equal(t, 2, cfg.Archive.MaxEntries)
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
		{name: "an empty enum", opts: []Option{WithFile(emptyEnumFile)}, wantMsg: `config: invalid: type "s": enum is empty: it leaves no value`},
		{name: "a custom type without a definition", opts: []Option{WithFile(nullTypeFile)}, wantMsg: `config: invalid: null-type.yaml: type "environment" has no definition`},
		{name: "a custom type with an empty definition", opts: []Option{WithFile(emptyTypeFile)}, wantMsg: `config: invalid: empty-type.yaml: type "r" has no definition`},
		{
			name: "custom type names in lower case, as every key",
			opts: []Option{WithFile(upperTypeFile), WithOverrides("types.Replicas.type=integer")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, map[string]Type{"environment": {Type: TypeString}, "replicas": {Type: TypeInteger}}, cfg.Types)
			},
		},
		{name: "missing file", opts: []Option{WithFile("absent.yaml")}, wantMsg: "config: read absent.yaml"},
		{name: "override without '='", opts: []Option{WithOverrides("execution.scenario_timeout")}, wantMsg: `config: override "execution.scenario_timeout" is not key=value`},
		{name: "override without key", opts: []Option{WithOverrides("=5m")}, wantMsg: `config: override "=5m" is not key=value`},
		{name: "text that is no integer, from the overrides", opts: []Option{WithOverrides("archive.max_entries=many")}, wantMsg: "'archive.max_entries' cannot parse value as 'int'"},
		{name: "text that is no integer in a type, from the overrides", opts: []Option{WithFile(typesFile), WithOverrides("types.x.minlength=abc")}, wantMsg: "'types[x].minLength' cannot parse value as 'int'"},
		{name: "text that is no number in a type, from the overrides", opts: []Option{WithFile(typesFile), WithOverrides("types.replicas.minimum=low")}, wantMsg: "'types[replicas].minimum' cannot parse value as 'float64'"},
		{
			name:    "text that is no integer, from the environment",
			env:     map[string]string{"SAURON_ARCHIVE_MAX_ENTRIES": "many"},
			wantMsg: "'archive.max_entries' cannot parse value as 'int'",
		},
		{
			name:    "text that is no integer in a type, from the environment",
			env:     map[string]string{"SAURON_TYPES_ENVIRONMENT_MINLENGTH": "abc"},
			opts:    []Option{WithFile(typesFile)},
			wantMsg: "'types[environment].minLength' cannot parse value as 'int'",
		},
		{
			name:    "text that is no boolean, from the environment",
			env:     map[string]string{"SAURON_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "maybe"},
			wantMsg: "'execution.post_execution_cleanup.enabled' cannot parse value as 'bool'",
		},
		{
			name: "a repository without token loads: credentials are a command's requirement",
			opts: []Option{WithOverrides("repository.kind=gitlab", "repository.url=https://gitlab.local")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitLab, URL: "https://gitlab.local", CommitMessage: defaultCommitMessage}, cfg.Repository)
			},
		},
		{
			name: "http and archive defaults",
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, HTTP{Proxy: Proxy{NoProxy: []string{}}, Download: Download{Retry: Retry{MaxAttempts: 3, Backoff: 2 * time.Second}, MaxSize: 1 << 30, ConnectTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second}}, cfg.HTTP)
				assert.Equal(t, Archive{MaxExtractedSize: 2 << 30, MaxEntries: 100000, MaxSavedEntrySize: 1 << 20}, cfg.Archive)
			},
		},
		{
			name: "http and archive from the file",
			opts: []Option{WithFile(httpFile), WithOverrides("http.servers.nexus.security.password=p")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, HTTP{
					TLS:      TLS{InsecureSkipVerify: true},
					Proxy:    Proxy{URL: "http://proxy.local:3128", Username: "me", NoProxy: []string{".local", "10.0.0.0/8"}},
					Download: Download{Retry: Retry{MaxAttempts: 5, Backoff: time.Second}, MaxSize: 512 << 20, ConnectTimeout: 3 * time.Second, ReadTimeout: 7 * time.Second},
					Servers: map[string]Server{
						"nexus":  {URL: "https://nexus.local/repository/", Security: Security{Type: SecurityBasic, Username: "ci", Password: "p"}},
						"gitlab": {URL: "https://gitlab.local/api/", Security: Security{Type: SecurityRepository}},
					},
				}, cfg.HTTP)
				assert.Equal(t, Archive{MaxExtractedSize: 1_000_000_000, MaxEntries: 10, MaxSavedEntrySize: 2 << 10}, cfg.Archive)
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
		{name: "a size that is no size, from the environment", env: map[string]string{"SAURON_HTTP_DOWNLOAD_MAX_SIZE": "big"}, wantMsg: `'http.download.max_size' "big" is not a size`},
		{name: "no attempt, from the overrides", opts: []Option{WithOverrides("http.download.max_attempts=0")}, wantMsg: "config: invalid: http.download.max_attempts 0: at least 1"},
		{name: "a CA file that is not there", opts: []Option{WithOverrides("http.tls.ca_file=absent.pem")}, wantMsg: `config: invalid: http.tls.ca_file "absent.pem"`},
		{
			name: "registries and commands defaults",
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Registries{
					Maven:     Registry{PullWait: time.Minute, Retry: defaultRetry},
					Npm:       NpmRegistry{Registry: Registry{PullWait: time.Minute, Retry: defaultRetry}, Client: ClientAuto},
					Container: ContainerRegistry{Provider: ProviderDocker, PullWait: time.Minute, Platform: "linux/" + runtime.GOARCH, Retry: defaultRetry},
				}, cfg.Registries)
				assert.Equal(t, Commands{Environment: []string{}, MaxOutput: 1 << 20}, cfg.Execution.Commands)
			},
		},
		{
			name: "registries and commands from the file",
			opts: []Option{WithFile(registriesFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Registries{
					Maven:     Registry{Server: "nexus", PullWait: 5 * time.Minute, Retry: Retry{MaxAttempts: 5, Backoff: time.Second}},
					Npm:       NpmRegistry{Registry: Registry{Server: "npm_internal", PullWait: time.Minute, Retry: defaultRetry}, Client: ClientPnpm},
					Container: ContainerRegistry{Provider: ProviderPodman, PullWait: 2 * time.Minute, Platform: "linux/arm64", Retry: Retry{MaxAttempts: 2, Backoff: 500 * time.Millisecond}},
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
		{
			name: "registry attempts from the environment",
			env:  map[string]string{"SAURON_REGISTRIES_NPM_MAX_ATTEMPTS": "7", "SAURON_REGISTRIES_NPM_BACKOFF": "3s"},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Retry{MaxAttempts: 7, Backoff: 3 * time.Second}, cfg.Registries.Npm.Retry)
			},
		},
		{name: "no registry attempt, from the overrides", opts: []Option{WithOverrides("registries.container.max_attempts=0")}, wantMsg: "config: invalid: registries.container.max_attempts 0: at least 1"},
		{
			name: "execution and engine defaults",
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, JobLogs{MaxSize: 64 << 20}, cfg.Execution.Logs)
				assert.Equal(t, Poll{Initial: time.Second, Max: 5 * time.Second}, cfg.Execution.Poll)
			},
		},
		{
			name: "execution and engine from the file",
			opts: []Option{WithFile(limitsFile)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, JobLogs{MaxSize: 8 << 20}, cfg.Execution.Logs)
				assert.Equal(t, Poll{Initial: 500 * time.Millisecond, Max: 2 * time.Second}, cfg.Execution.Poll)
			},
		},
		{
			name: "execution from the environment",
			env:  map[string]string{"SAURON_EXECUTION_LOGS_MAX_SIZE": "1MiB", "SAURON_EXECUTION_POLL_INITIAL": "2s", "SAURON_EXECUTION_POLL_MAX": "10s"},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, JobLogs{MaxSize: 1 << 20}, cfg.Execution.Logs)
				assert.Equal(t, Poll{Initial: 2 * time.Second, Max: 10 * time.Second}, cfg.Execution.Poll)
			},
		},
		{name: "a log size of none, from the overrides", opts: []Option{WithOverrides("execution.logs.max_size=0B")}, wantMsg: "config: invalid: execution.logs.max_size 0: must be positive"},
		{name: "a first interval over the longest, from the overrides", opts: []Option{WithOverrides("execution.poll.initial=1m")}, wantMsg: "config: invalid: execution.poll.initial 1m0s: more than execution.poll.max 5s"},
		{name: "no saved entry size, from the overrides", opts: []Option{WithOverrides("archive.max_saved_entry_size=0B")}, wantMsg: "config: invalid: archive.max_saved_entry_size 0: must be positive"},
		{name: "a removed key: the execution's concurrency", opts: []Option{WithFile(removedKeyFile)}, wantMsg: "config: invalid: unknown keys execution.concurrency"},
		{name: "a removed key: an engine's concurrency", opts: []Option{WithFile(removedArgoKey)}, wantMsg: `config: invalid: engine "argo-prod": unknown keys concurrency`},
		{name: "a removed key: the repository's CI's concurrency", opts: []Option{WithFile(removedRefKey)}, wantMsg: `engine "ci": $ref: repository takes no other key, found concurrency`},
		{name: "a registry server not declared", opts: []Option{WithOverrides("registries.maven.server=nexus")}, wantMsg: `config: invalid: registries.maven.server "nexus": not a server of http.servers`},
		{name: "the npm client from the environment", env: map[string]string{"SAURON_REGISTRIES_NPM_CLIENT": "yarn"}, want: func(t *testing.T, cfg Configuration) {
			assert.Equal(t, ClientYarn, cfg.Registries.Npm.Client)
		}},
		{name: "another npm client", opts: []Option{WithOverrides("registries.npm.client=bun")}, wantMsg: `config: invalid: registries.npm.client "bun" is not auto, npm, pnpm or yarn`},
		{name: "another container provider", opts: []Option{WithOverrides("registries.container.provider=nerdctl")}, wantMsg: `config: invalid: registries.container.provider "nerdctl" is not docker or podman`},
		{name: "a variable of Sauron's own passed to commands", opts: []Option{WithOverrides("execution.commands.environment=SAURON_REPOSITORY_TOKEN")}, wantMsg: `config: invalid: execution.commands.environment "SAURON_REPOSITORY_TOKEN": a SAURON_ variable is never passed to a command`},
		{name: "a maven server with no settings.xml id", opts: []Option{WithFile(registriesFile), WithOverrides("http.servers.nexus.security.server=")}, wantMsg: `config: invalid: http.servers "nexus": security maven needs server`},
		{
			name:    "credentials in the repository's url, from the environment, never quoted",
			env:     map[string]string{"SAURON_REPOSITORY_URL": "https://oauth2:" + secretPwd + "@gitlab.local"},
			opts:    []Option{WithFile(configFile)},
			wantMsg: "config: invalid: repository.url: holds credentials: set repository.token",
		},
		{
			name:    "credentials in the repository's url, from the overrides, never quoted",
			opts:    []Option{WithOverrides("repository.kind=gitlab", "repository.url=https://"+secretPwd+"@gitlab.local")},
			wantMsg: "config: invalid: repository.url: holds credentials: set repository.token",
		},
		{
			name:    "credentials in an engine's url, never quoted",
			opts:    []Option{WithFile(configFile), WithOverrides("engines.argo-prod.url=https://u:" + secretPwd + "@argo.local")},
			wantMsg: `config: invalid: engine "argo-prod": url: holds credentials: set token`,
		},
		{name: "a malformed engine", opts: []Option{WithFile(configFile), WithOverrides("engines.argo-prod.refParameter=")}, wantMsg: `config: invalid: engine "argo-prod": refParameter is required`},
		{name: "unknown keys in the file, by their paths", opts: []Option{WithFile(extraKeysFile)}, wantMsg: "config: invalid: unknown keys execution.timeout, timeout"},
		{name: "an unknown key from the overrides", opts: []Option{WithOverrides("execution.timeout=5m")}, wantMsg: "config: invalid: unknown keys execution.timeout"},
		{name: "an unknown key of a server, from the overrides", opts: []Option{WithFile(httpFile), WithOverrides("http.servers.nexus.security.realm=r")}, wantMsg: "config: invalid: unknown keys http.servers[nexus].security.realm"},
		{name: "an unknown key of a plugin, outside its settings", opts: []Option{WithFile(pluginsFile), WithOverrides("plugins.nexus.version=1")}, wantMsg: "config: invalid: unknown keys plugins[nexus].version"},
		{name: "an engine's unknown key, the engine's own error", opts: []Option{WithFile(configFile), WithOverrides("engines.argo-prod.timeout=5m")}, wantMsg: `config: invalid: engine "argo-prod": unknown keys timeout`},
		{name: "a custom type's unknown keyword, the type's own error", opts: []Option{WithFile(typesFile), WithOverrides("types.replicas.multipleof=2")}, wantMsg: `config: invalid: type "replicas": unknown keywords multipleof`},
		{name: "parameters from the overrides", opts: []Option{WithOverrides("parameters.version=1")}, wantMsg: "config: invalid: parameters belong to a run"},
		{
			name: "a variable naming no key is not read: the environment sets only known keys",
			env:  map[string]string{"SAURON_EXECUTION_TIMEOUT": "5m"},
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, 30*time.Minute, cfg.Execution.ScenarioTimeout) },
		},
		{
			name: "the variable prefix, kept for the messages",
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, "SAURON", cfg.EnvPrefix) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			clearHostEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			t.Chdir(writeConfigurationFiles(t))

			// Act
			cfg, err := Load("SAURON", tt.opts...)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				assert.NotContains(t, err.Error(), secretPwd)
				return
			}
			require.NoError(t, err)
			tt.want(t, cfg)
		})
	}
}

func TestLoadConcurrency(t *testing.T) {
	maxConcurrency := MachineConcurrencyLimit()
	tests := []struct {
		name    string
		opts    []Option
		want    int
		wantMsg string
	}{
		{name: "none given is one", want: 1},
		{name: "the machine's ceiling", opts: []Option{WithConcurrency(maxConcurrency)}, want: maxConcurrency},
		{
			name:    "above the machine's ceiling",
			opts:    []Option{WithConcurrency(maxConcurrency + 1)},
			wantMsg: fmt.Sprintf("concurrency %d: at most %d on this machine", maxConcurrency+1, maxConcurrency),
		},
		{name: "none", opts: []Option{WithConcurrency(0)}, wantMsg: "concurrency 0: at least 1"},
		{name: "below none", opts: []Option{WithConcurrency(-1)}, wantMsg: "concurrency -1: at least 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			clearHostEnv(t)

			// Act
			cfg, err := Load("SAURON", tt.opts...)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorIs(t, err, ErrInvalid)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.Concurrency)
		})
	}
}

func TestLoadReadsTheFileInHome(t *testing.T) {
	const (
		yamlFile = "configuration.yaml"
		jsonFile = "configuration.json"
		yaml45m  = header + "spec:\n  execution:\n    scenario_timeout: 45m\n"
		json20m  = `{"apiVersion":"sauron.raitonbl.github.io/v1","kind":"Configuration","spec":{"execution":{"scenario_timeout":"20m"}}}`
	)
	tests := []struct {
		name    string
		files   map[string]string
		dirs    []string
		env     map[string]string
		opts    []Option
		want    time.Duration
		wantMsg string
	}{
		{name: "no file in home: the defaults", want: 30 * time.Minute},
		{name: "configuration.yaml", files: map[string]string{yamlFile: yaml45m}, want: 45 * time.Minute},
		{name: "configuration.json", files: map[string]string{jsonFile: json20m}, want: 20 * time.Minute},
		{name: "both: the YAML, the JSON never read", files: map[string]string{yamlFile: yaml45m, jsonFile: "{not json"}, want: 45 * time.Minute},
		{
			name:  "--config wins and home's file is never read",
			files: map[string]string{yamlFile: "{not yaml", "other.yaml": header + "spec:\n  execution:\n    scenario_timeout: 10m\n"},
			opts:  []Option{WithFile("other.yaml")},
			want:  10 * time.Minute,
		},
		{name: "no header", files: map[string]string{yamlFile: "spec: {}\n"}, wantMsg: `apiVersion "" is not sauron.raitonbl.github.io/v1`},
		{name: "unparseable", files: map[string]string{yamlFile: "spec: [\n"}, wantMsg: "config: read "},
		{name: "a directory", dirs: []string{yamlFile}, wantMsg: "config: read "},
		{
			name:  "the environment over home's file",
			files: map[string]string{yamlFile: yaml45m},
			env:   map[string]string{"SAURON_EXECUTION_SCENARIO_TIMEOUT": "1h"},
			want:  time.Hour,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			clearHostEnv(t)
			home := writeFiles(t, tt.files)
			for _, dir := range tt.dirs {
				require.NoError(t, os.Mkdir(filepath.Join(home, dir), 0o755))
			}
			t.Setenv("SAURON_HOME", home)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			t.Chdir(home)

			// Act
			cfg, err := Load("SAURON", tt.opts...)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				assert.ErrorContains(t, err, filepath.Join(home, yamlFile))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.Execution.ScenarioTimeout)
		})
	}
}

func TestLoadLeavesTheFileInHomeAsItIs(t *testing.T) {
	// Arrange
	clearHostEnv(t)
	home := writeFiles(t, map[string]string{"configuration.yaml": header + "spec:\n  execution:\n    scenario_timeout: 45m\n"})
	t.Setenv("SAURON_HOME", home)
	path := filepath.Join(home, "configuration.yaml")
	before, err := os.Stat(path)
	require.NoError(t, err)
	content, err := os.ReadFile(path)
	require.NoError(t, err)

	// Act
	_, err = Load("SAURON")

	// Assert
	require.NoError(t, err)
	after, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, before.ModTime(), after.ModTime())
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, content, got)
	assert.NoFileExists(t, filepath.Join(home, "configuration.json"))
}

func TestLoadRefusesWrongTypes(t *testing.T) {
	for _, tt := range wrongTypeSpecs {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Chdir(writeConfigurationFiles(t))

			// Act
			_, err := Load("SAURON", WithFile(tt.file))

			// Assert
			require.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.file)
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestValidParameterName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{name: "version", want: true},
		{name: "_x1", want: true},
		{name: "Version_2", want: true},
		{name: "1version", want: false},
		{name: "", want: false},
		{name: "a-b", want: false},
		{name: "a.b", want: false},
		{name: "é", want: false},
		{name: "a b", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			name := tt.name

			// Act
			got := ValidParameterName(name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
