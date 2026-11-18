package config

import (
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
)

const file = "/etc/hecate.yaml"

// newFs returns an in-memory filesystem holding the configuration file.
func newFs(t *testing.T) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, file, []byte(`
services:
  internal-gitlab: { type: gitlab, url: https://gitlab.local, token-file: /run/token }
execution:
  workflow_timeout: 30m
`), 0o600))
	return fs
}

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
			// Arrange
			build := BuildInfo{Name: tt.app}

			// Act
			got := build.EnvPrefix()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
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
				assert.Equal(t, 5*time.Minute, cfg.Execution.JobTimeout)
				assert.Equal(t, 60*time.Minute, cfg.Execution.WorkflowTimeout)
				assert.True(t, cfg.Execution.PostExecutionCleanup.Enabled)
			},
		},
		{
			name: "file over defaults, unknown service keys kept as settings",
			opts: []Option{WithFile(file)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 30*time.Minute, cfg.Execution.WorkflowTimeout)
				assert.Equal(t, Service{Type: "gitlab", URL: "https://gitlab.local", Settings: map[string]any{"token-file": "/run/token"}}, cfg.Services["internal-gitlab"])
			},
		},
		{
			name: "environment under the application's prefix over the file",
			env:  map[string]string{"HECATE_EXECUTION_WORKFLOW_TIMEOUT": "45m", "HECATE_EXECUTION_POST_EXECUTION_CLEANUP_ENABLED": "false"},
			opts: []Option{WithFile(file)},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 45*time.Minute, cfg.Execution.WorkflowTimeout)
				assert.False(t, cfg.Execution.PostExecutionCleanup.Enabled)
			},
		},
		{
			name: "overrides over the environment",
			env:  map[string]string{"HECATE_EXECUTION_JOB_TIMEOUT": "7m"},
			opts: []Option{WithOverrides("execution.job_timeout=9m")},
			want: func(t *testing.T, cfg Configuration) {
				assert.Equal(t, 9*time.Minute, cfg.Execution.JobTimeout)
			},
		},
		{name: "missing file", opts: []Option{WithFile("/absent.yaml")}, wantErr: "config: read /absent.yaml"},
		{name: "override without '='", opts: []Option{WithOverrides("execution.job_timeout")}, wantErr: `config: override "execution.job_timeout" is not key=value`},
		{name: "override without key", opts: []Option{WithOverrides("=5m")}, wantErr: `config: override "=5m" is not key=value`},
		{name: "value that does not decode", opts: []Option{WithOverrides("execution.concurrency=many")}, wantErr: "config: decode"},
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

func TestNewFxOptions(t *testing.T) {
	tests := []struct {
		name      string
		opts      []Option
		wantLevel string
		wantErr   string
	}{
		{name: "provides the build and the configuration", opts: []Option{WithFile(file), WithOverrides("log.level=debug")}, wantLevel: "debug"},
		{name: "always loads the configuration, so a bad source fails the graph", opts: []Option{WithOverrides("no-equals")}, wantErr: `config: override "no-equals" is not key=value`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var (
				build BuildInfo
				cfg   Configuration
			)
			app := fx.New(fx.NopLogger, fx.Supply(fx.Annotate(newFs(t), fx.As(new(afero.Fs)))), NewFxOptions(BuildInfo{Name: "hecate"}, tt.opts...), fx.Populate(&build, &cfg))

			// Act
			err := app.Err()

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "hecate", build.Name)
			assert.Equal(t, tt.wantLevel, cfg.Log.Level)
		})
	}
}
