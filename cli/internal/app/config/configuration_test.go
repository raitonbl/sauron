package config

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
					"commands":               map[string]any{"environment": []string{}, "max_output": int64(0)},
				},
				"registries": Registries{}.public(),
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
				Execution: Execution{
					ScenarioTimeout: 30 * time.Minute, Concurrency: 1, PostExecutionCleanup: Cleanup{Enabled: true},
					Commands: Commands{Environment: []string{"JAVA_HOME"}, MaxOutput: 1 << 20},
				},
				Registries: Registries{Maven: Registry{Server: "nexus", PullWait: time.Minute}, Container: ContainerRegistry{Provider: ProviderDocker}},
				Plugins:    map[string]Plugin{"registry": {Settings: map[string]any{"token": secret}}},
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
					"commands":               map[string]any{"environment": []string{"JAVA_HOME"}, "max_output": int64(1 << 20)},
				},
				"registries": Registries{Maven: Registry{Server: "nexus", PullWait: time.Minute}, Container: ContainerRegistry{Provider: ProviderDocker}}.public(),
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

func TestCommandsValidate(t *testing.T) {
	tests := []struct {
		name        string
		environment []string
		wantErr     []string
	}{
		{name: "no variable"},
		{name: "variable names", environment: []string{"JAVA_HOME", "MAVEN_OPTS", "_private", "lower_case1"}},
		{name: "a name that is not one", environment: []string{"MY-VAR"}, wantErr: []string{`execution.commands.environment "MY-VAR": not a variable name`}},
		{name: "a name starting with a digit", environment: []string{"1PATH"}, wantErr: []string{`execution.commands.environment "1PATH": not a variable name`}},
		{name: "an empty name", environment: []string{""}, wantErr: []string{`execution.commands.environment "": not a variable name`}},
		{name: "a name of Sauron's own", environment: []string{"SAURON_REPOSITORY_TOKEN"}, wantErr: []string{`execution.commands.environment "SAURON_REPOSITORY_TOKEN": a SAURON_ variable is never passed to a command`}},
		{name: "a name of Sauron's own, in lower case", environment: []string{"sauron_home"}, wantErr: []string{`execution.commands.environment "sauron_home": a SAURON_ variable is never passed to a command`}},
		{name: "every failure is reported", environment: []string{"A-B", "SAURON_X"}, wantErr: []string{`"A-B"`, `"SAURON_X"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := Commands{Environment: tt.environment}

			// Act
			err := c.validate("SAURON")

			// Assert
			if len(tt.wantErr) == 0 {
				require.NoError(t, err)
				return
			}
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}
