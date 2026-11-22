package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	file           = "/etc/hecate.yaml"
	pluginsFile    = "/etc/plugins.yaml"
	parametersFile = "/etc/parameters.yaml"
)

// newFs returns an in-memory filesystem holding the configuration files.
func newFs(t *testing.T) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, file, []byte(`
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
`), 0o600))
	require.NoError(t, afero.WriteFile(fs, pluginsFile, []byte(`
plugins:
  Registry:
    file: registry.plugin
    settings:
      url: https://nexus.local
      authToken: t
  nexus:
    file: /opt/nexus.plugin
`), 0o600))
	require.NoError(t, afero.WriteFile(fs, parametersFile, []byte("parameters:\n  version: 1.0\n"), 0o600))
	return fs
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
			env:  map[string]string{"HECATE_REPOSITORY_TOKEN": "from-env", "HECATE_REPOSITORY_URL": "https://other.local"},
			opts: []Option{WithFile(file)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitLab, URL: "https://other.local", Token: "from-env"}, cfg.Repository)
			},
		},
		{
			name: "repository with no file at all",
			env:  map[string]string{"HECATE_REPOSITORY_KIND": "github", "HECATE_REPOSITORY_TOKEN": "t"},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, Repository{Kind: KindGitHub, Token: "t"}, cfg.Repository)
			},
		},
		{
			name: "environment under the application's prefix over the file",
			env:  map[string]string{"HECATE_EXECUTION_SCENARIO_TIMEOUT": "45m", "HECATE_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "false"},
			opts: []Option{WithFile(file)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 45*time.Minute, cfg.Execution.ScenarioTimeout)
				assert.False(t, cfg.Execution.PostExecutionCleanup.Enabled)
			},
		},
		{
			name: "overrides over the environment",
			env:  map[string]string{"HECATE_EXECUTION_SCENARIO_TIMEOUT": "7m"},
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
				assert.Equal(t, filepath.Join(user, ".hecate"), cfg.Home)
				assert.Equal(t, filepath.Join(user, ".hecate", "plugin"), cfg.PluginHome())
			},
		},
		{
			name: "home from the environment",
			env:  map[string]string{"HECATE_HOME": "/opt/hecate"},
			want: func(t *testing.T, cfg Configuration) { assert.Equal(t, "/opt/hecate", cfg.Home) },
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
			env:  map[string]string{"HECATE_PARAMETER_VERSION": "1.0", "HECATE_PARAMETER_ENV": "dev"},
			opts: []Option{WithParameters("version=1.2.3", "extra=a=b")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, map[string]string{"version": "1.2.3", "env": "dev", "extra": "a=b"}, cfg.Parameters)
			},
		},
		{name: "a parameter that is not name=value", opts: []Option{WithParameters("version")}, wantErr: `config: invalid: parameter "version" is not name=value`},
		{name: "a parameter name that is not a name", opts: []Option{WithParameters("my-version=1")}, wantErr: `config: invalid: parameter "my-version=1"`},
		{name: "parameters in the file", opts: []Option{WithFile(parametersFile)}, wantErr: "config: invalid: parameters belong to a run"},
		{name: "a plugin without a file", opts: []Option{WithOverrides("plugins.registry.settings.url=x")}, wantErr: `config: invalid: plugin "registry": file is required`},
		{name: "missing file", opts: []Option{WithFile("/absent.yaml")}, wantErr: "config: read /absent.yaml"},
		{name: "override without '='", opts: []Option{WithOverrides("execution.scenario_timeout")}, wantErr: `config: override "execution.scenario_timeout" is not key=value`},
		{name: "override without key", opts: []Option{WithOverrides("=5m")}, wantErr: `config: override "=5m" is not key=value`},
		{name: "value that does not decode", opts: []Option{WithOverrides("execution.concurrency=many")}, wantErr: "config: decode"},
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
			cfg, err := load(fs, "HECATE", tt.opts...)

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
