package runtime

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestNewRunContext(t *testing.T) {
	cfg := config.Configuration{
		Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "secret"},
		Engines: map[string]config.Engine{
			"gitlab-ci": {Ref: config.RefRepository},
			"argo-prod": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", GitRefParameter: "git-ref", Token: "secret"},
		},
		Execution: config.Execution{
			ScenarioTimeout: 30 * time.Minute, PostExecutionCleanup: config.Cleanup{Enabled: true},
			Commands: config.Commands{Environment: []string{"JAVA_HOME"}, MaxOutput: 1 << 20},
		},
		Registries: config.Registries{
			Maven:     config.Registry{Server: "nexus", PullWait: 5 * time.Minute},
			Npm:       config.NpmRegistry{Registry: config.Registry{PullWait: time.Minute}, Client: config.ClientAuto},
			Container: config.ContainerRegistry{Provider: config.ProviderDocker, PullWait: time.Minute, Platform: "linux/amd64"},
		},
		HTTP: config.HTTP{Servers: map[string]config.Server{
			"nexus": {URL: "https://nexus.local", Security: config.Security{Type: config.SecurityBearer, Token: "secret"}},
		}},
		Plugins:    map[string]config.Plugin{"registry": {Settings: map[string]any{"token": "secret"}}},
		Parameters: map[string]string{"version": "1.2.3"},
	}
	configuration := map[string]any{
		"repository": map[string]any{"kind": "gitlab", "url": "https://gitlab.local"},
		"engines": map[string]any{
			"gitlab-ci": map[string]any{"kind": "", "url": "", "namespace": "", "refParameter": "", "$ref": "repository"},
			"argo-prod": map[string]any{"kind": "argo-workflows", "url": "https://argo.local", "namespace": "ci", "refParameter": "git-ref", "$ref": ""},
		},
		"execution": map[string]any{
			"scenario_timeout": "30m0s", "post_execution_cleanup": map[string]any{"enabled": true},
			"commands": map[string]any{"environment": []string{"JAVA_HOME"}, "max_output": int64(1 << 20)},
		},
		"registries": map[string]any{
			"maven":     map[string]any{"server": "nexus", "pull_wait": "5m0s"},
			"npm":       map[string]any{"server": "", "pull_wait": "1m0s", "client": "auto"},
			"container": map[string]any{"provider": "docker", "pull_wait": "1m0s", "platform": "linux/amd64"},
		},
	}
	tests := []struct {
		name   string
		engine string
		want   Engine
	}{
		{name: "the repository's own CI", engine: "gitlab-ci", want: Engine{Name: "gitlab-ci", Kind: "gitlab", URL: "https://gitlab.local"}},
		{name: "another engine", engine: "argo-prod", want: Engine{Name: "argo-prod", Kind: "argo-workflows", URL: "https://argo.local", Namespace: "ci"}},
		{name: "no engine", want: Engine{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := cfg
			c.EngineName = tt.engine
			before := time.Now()

			// Act
			got := NewRunContext(c)

			// Assert
			assert.WithinRange(t, got.Date, before, time.Now())
			assert.Equal(t, time.UTC, got.Date.Location())
			assert.Equal(t, RunContext{
				Parameters:    map[string]string{"version": "1.2.3"},
				Configuration: configuration,
				Repository:    Repository{Kind: "gitlab", URL: "https://gitlab.local"},
				Engine:        tt.want,
				Date:          got.Date,
				HTTPServers:   map[string]string{"nexus": "https://nexus.local"},
			}, got)
		})
	}
}

func TestNewRunContextKeepsThePinnedDate(t *testing.T) {
	// Arrange
	pinned := time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)

	// Act
	got := NewRunContext(config.Configuration{Date: pinned})

	// Assert
	assert.Equal(t, pinned, got.Date)
}

func TestNewRunContextReachesNoSecret(t *testing.T) {
	// Arrange
	cfg := config.Configuration{
		Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "s3cr3t"},
		HTTP: config.HTTP{Servers: map[string]config.Server{
			"basic":  {URL: "https://a.local", Security: config.Security{Type: config.SecurityBasic, Username: "u", Password: "s3cr3t"}},
			"bearer": {URL: "https://b.local", Security: config.Security{Type: config.SecurityBearer, Token: "s3cr3t"}},
			"header": {URL: "https://c.local", Security: config.Security{Type: config.SecurityHeader, Header: "X-Key", Value: "s3cr3t"}},
		}},
	}

	// Act
	got, err := templateData(NewState(), NewRunContext(cfg))

	// Assert
	require.NoError(t, err)
	assert.NotContains(t, fmt.Sprint(got), "s3cr3t")
	assert.Equal(t, map[string]any{"URL": "https://b.local"}, got["HTTP"].(map[string]any)["Servers"].(map[string]any)["bearer"])
}

func TestRunContextParametersOf(t *testing.T) {
	rc := NewRunContext(config.Configuration{
		Parameters:       map[string]string{"env": "local"},
		PresetParameters: map[string]map[string]string{"dev": {"env": "dev"}},
	})
	tests := []struct {
		name   string
		preset string
		want   map[string]string
	}{
		{name: "no preset", preset: "", want: map[string]string{"env": "local"}},
		{name: "a preset", preset: "dev", want: map[string]string{"env": "dev"}},
		{name: "a preset the run has no values of", preset: "qa", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := rc.ParametersOf(tt.preset)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
