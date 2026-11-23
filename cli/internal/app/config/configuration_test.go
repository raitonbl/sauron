package config

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestConfigurationEngine(t *testing.T) {
	ci := Engine{Ref: RefRepository}
	tests := []struct {
		name   string
		cfg    Configuration
		want   Engine
		wantOK bool
	}{
		{name: "no engine selected", cfg: Configuration{Engines: map[string]Engine{"ci": ci}}},
		{name: "the selected engine", cfg: Configuration{Engines: map[string]Engine{"ci": ci}, EngineName: "ci"}, want: ci, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg

			// Act
			got, ok := cfg.Engine()

			// Assert
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}

func TestConfigurationPublic(t *testing.T) {
	const secret = "s3cr3t-token"
	tests := []struct {
		name string
		cfg  Configuration
		want map[string]any
	}{
		{
			name: "empty",
			cfg:  Configuration{},
			want: map[string]any{
				"repository": map[string]any{"kind": "", "url": ""},
				"engines":    map[string]any{},
				"execution": map[string]any{
					"concurrency":            0,
					"scenario_timeout":       "0s",
					"post_execution_cleanup": map[string]any{"enabled": false},
				},
			},
		},
		{
			name: "tokens set",
			cfg: Configuration{
				Repository: Repository{Kind: KindGitLab, URL: "https://gitlab.local", Token: secret},
				Engines: map[string]Engine{
					"gitlab-ci": {Ref: RefRepository},
					"argo-prod": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Token: secret},
				},
				Execution: Execution{ScenarioTimeout: 30 * time.Minute, Concurrency: 1, PostExecutionCleanup: Cleanup{Enabled: true}},
				Plugins:   map[string]Plugin{"registry": {Settings: map[string]any{"token": secret}}},
				HTTP: HTTP{
					Proxy:   Proxy{URL: "http://proxy.local", Username: "u", Password: secret},
					Servers: map[string]Server{"nexus": {URL: "https://nexus.local", Security: Security{Type: SecurityBearer, Token: secret}}},
				},
				Archive: Archive{MaxEntries: 1},
			},
			want: map[string]any{
				"repository": map[string]any{"kind": "gitlab", "url": "https://gitlab.local"},
				"engines": map[string]any{
					"gitlab-ci": map[string]any{"kind": "", "url": "", "namespace": "", "refParameter": "", "$ref": "repository"},
					"argo-prod": map[string]any{"kind": "argo-workflows", "url": "https://argo.local", "namespace": "ci", "refParameter": "git-ref", "$ref": ""},
				},
				"execution": map[string]any{
					"concurrency":            1,
					"scenario_timeout":       "30m0s",
					"post_execution_cleanup": map[string]any{"enabled": true},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg

			// Act
			got := cfg.Public()

			// Assert
			assert.Equal(t, tt.want, got)
			assert.NotContains(t, fmt.Sprint(got), secret)
			assert.NotContains(t, fmt.Sprint(got), "token")
		})
	}
}
