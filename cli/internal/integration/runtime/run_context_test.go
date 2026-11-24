package runtime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewRunContext(t *testing.T) {
	cfg := config.Configuration{
		Repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "secret"},
		Engines: map[string]config.Engine{
			"gitlab-ci": {Ref: config.RefRepository},
			"argo-prod": {Kind: config.KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Token: "secret"},
		},
		Execution: config.Execution{
			ScenarioTimeout: 30 * time.Minute, Concurrency: 1, PostExecutionCleanup: config.Cleanup{Enabled: true},
			Commands: config.Commands{Environment: []string{"JAVA_HOME"}, MaxOutput: 1 << 20},
		},
		Registries: config.Registries{
			Maven:     config.Registry{Server: "nexus", PullWait: 5 * time.Minute},
			Npm:       config.NpmRegistry{Registry: config.Registry{PullWait: time.Minute}, Client: config.ClientAuto},
			Container: config.ContainerRegistry{Provider: config.ProviderDocker, PullWait: time.Minute, Platform: "linux/amd64"},
		},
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
			"scenario_timeout": "30m0s", "concurrency": 1, "post_execution_cleanup": map[string]any{"enabled": true},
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

			// Act
			got := NewRunContext(c)

			// Assert
			assert.Equal(t, RunContext{
				Parameters:    map[string]string{"version": "1.2.3"},
				Configuration: configuration,
				Repository:    Repository{Kind: "gitlab", URL: "https://gitlab.local"},
				Engine:        tt.want,
			}, got)
		})
	}
}
