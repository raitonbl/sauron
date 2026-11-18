package config

import (
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildInfoEnvPrefix(t *testing.T) {
	tests := []struct {
		name string
		app  string
		want string
	}{
		{name: "lower case name", app: "hecate", want: "HECATE"},
		{name: "dashes become underscores", app: "my-hecate", want: "MY_HECATE"},
		{name: "dots become underscores", app: "acme.hecate", want: "ACME_HECATE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, BuildInfo{Name: tt.app}.EnvPrefix())
		})
	}
}

func TestLoad(t *testing.T) {
	const file = "/etc/hecate.yaml"
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, file, []byte(`
services:
  internal-gitlab: { type: gitlab, url: https://gitlab.local, token-file: /run/token }
execution:
  workflow_timeout: 30m
`), 0o600))

	tests := []struct {
		name   string
		env    map[string]string
		opts   []Option
		assert func(t *testing.T, cfg Configuration)
	}{
		{
			name: "defaults without a file",
			assert: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 5*time.Minute, cfg.Execution.JobTimeout)
				assert.Equal(t, 60*time.Minute, cfg.Execution.WorkflowTimeout)
				assert.True(t, cfg.Execution.PostExecutionCleanup.Enabled)
			},
		},
		{
			name: "file over defaults, unknown service keys kept as settings",
			opts: []Option{WithFile(file)},
			assert: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 30*time.Minute, cfg.Execution.WorkflowTimeout)
				require.Contains(t, cfg.Services, "internal-gitlab")
				svc := cfg.Services["internal-gitlab"]
				assert.Equal(t, "gitlab", svc.Type)
				assert.Equal(t, "https://gitlab.local", svc.URL)
				assert.Equal(t, "/run/token", svc.Settings["token-file"])
			},
		},
		{
			name: "environment under the application's prefix over the file",
			env:  map[string]string{"HECATE_EXECUTION_WORKFLOW_TIMEOUT": "45m", "HECATE_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "false"},
			opts: []Option{WithFile(file)},
			assert: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 45*time.Minute, cfg.Execution.WorkflowTimeout)
				assert.False(t, cfg.Execution.PostExecutionCleanup.Enabled)
			},
		},
		{
			name: "overrides over the environment",
			env:  map[string]string{"HECATE_EXECUTION_JOB_TIMEOUT": "7m"},
			opts: []Option{WithOverrides("execution.job_timeout=9m")},
			assert: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 9*time.Minute, cfg.Execution.JobTimeout)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			cfg, err := load(fs, "HECATE", tt.opts...)
			require.NoError(t, err)
			tt.assert(t, cfg)
		})
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		opts []Option
	}{
		{name: "missing file", opts: []Option{WithFile("/absent.yaml")}},
		{name: "override without '='", opts: []Option{WithOverrides("execution.job_timeout")}},
		{name: "override without key", opts: []Option{WithOverrides("=5m")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(afero.NewMemMapFs(), "HECATE", tt.opts...)
			assert.Error(t, err)
		})
	}
}
