package config

import (
	"fmt"
	"runtime"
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
		wantMsg     []string
	}{
		{name: "no variable"},
		{name: "variable names", environment: []string{"JAVA_HOME", "MAVEN_OPTS", "_private", "lower_case1"}},
		{name: "a name that is not one", environment: []string{"MY-VAR"}, wantMsg: []string{`execution.commands.environment "MY-VAR": not a variable name`}},
		{name: "a name starting with a digit", environment: []string{"1PATH"}, wantMsg: []string{`execution.commands.environment "1PATH": not a variable name`}},
		{name: "an empty name", environment: []string{""}, wantMsg: []string{`execution.commands.environment "": not a variable name`}},
		{name: "a name of Sauron's own", environment: []string{"SAURON_REPOSITORY_TOKEN"}, wantMsg: []string{`execution.commands.environment "SAURON_REPOSITORY_TOKEN": a SAURON_ variable is never passed to a command`}},
		{name: "a name of Sauron's own, in lower case", environment: []string{"sauron_home"}, wantMsg: []string{`execution.commands.environment "sauron_home": a SAURON_ variable is never passed to a command`}},
		{name: "every failure is reported", environment: []string{"A-B", "SAURON_X"}, wantMsg: []string{`"A-B"`, `"SAURON_X"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := Commands{Environment: tt.environment}

			// Act
			err := c.validate("SAURON")

			// Assert
			if len(tt.wantMsg) == 0 {
				require.NoError(t, err)
				return
			}
			for _, want := range tt.wantMsg {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestExecutionValidate(t *testing.T) {
	valid := validConfiguration().Execution
	with := func(change func(*Execution)) Execution {
		e := valid
		change(&e)
		return e
	}
	tests := []struct {
		name      string
		execution Execution
		wantMsg   []string
	}{
		{name: "the defaults", execution: Execution{Logs: Logs{MaxSize: 64 << 20}, Poll: Poll{Initial: time.Second, Max: 5 * time.Second}}},
		{name: "a poll that never grows", execution: with(func(e *Execution) { e.Poll = Poll{Initial: 2 * time.Second, Max: 2 * time.Second} })},
		{name: "no log size", execution: with(func(e *Execution) { e.Logs.MaxSize = 0 }), wantMsg: []string{"execution.logs.max_size 0: must be positive"}},
		{name: "a negative log size", execution: with(func(e *Execution) { e.Logs.MaxSize = -1 }), wantMsg: []string{"execution.logs.max_size -1: must be positive"}},
		{name: "no first probe interval", execution: with(func(e *Execution) { e.Poll.Initial = 0 }), wantMsg: []string{"execution.poll.initial 0s: must be positive"}},
		{name: "a first interval over the longest", execution: with(func(e *Execution) { e.Poll = Poll{Initial: 6 * time.Second, Max: 5 * time.Second} }), wantMsg: []string{"execution.poll.initial 6s: more than execution.poll.max 5s"}},
		{
			name:      "every failure is reported",
			execution: Execution{},
			wantMsg:   []string{"execution.logs.max_size", "execution.poll.initial"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e := tt.execution

			// Act
			err := e.validate()

			// Assert
			if len(tt.wantMsg) == 0 {
				require.NoError(t, err)
				return
			}
			for _, want := range tt.wantMsg {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestArchiveValidate(t *testing.T) {
	tests := []struct {
		name    string
		archive Archive
		wantMsg string
	}{
		{name: "the default", archive: Archive{MaxSavedEntrySize: 1 << 20}},
		{name: "no saved entry size", archive: Archive{}, wantMsg: "archive.max_saved_entry_size 0: must be positive"},
		{name: "a negative saved entry size", archive: Archive{MaxSavedEntrySize: -5}, wantMsg: "archive.max_saved_entry_size -5: must be positive"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			a := tt.archive

			// Act
			err := a.validate()

			// Assert
			if tt.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

func TestConfigurationConcurrency(t *testing.T) {
	procs := runtime.GOMAXPROCS(0)
	tests := []struct {
		name string
		cfg  Configuration
		want int
	}{
		{name: "none set means GOMAXPROCS", cfg: Configuration{}, want: procs},
		{name: "negative means GOMAXPROCS", cfg: Configuration{Execution: Execution{Concurrency: -1}}, want: procs},
		{name: "the execution limit", cfg: Configuration{Execution: Execution{Concurrency: 3}}, want: 3},
		{name: "an unset engine adds no cap", cfg: Configuration{Execution: Execution{Concurrency: 3}, EngineName: "ci", Engines: map[string]Engine{"ci": {}}}, want: 3},
		{name: "a lower engine wins", cfg: Configuration{Execution: Execution{Concurrency: 3}, EngineName: "ci", Engines: map[string]Engine{"ci": {Concurrency: new(2)}}}, want: 2},
		{name: "a higher engine does not raise", cfg: Configuration{Execution: Execution{Concurrency: 3}, EngineName: "ci", Engines: map[string]Engine{"ci": {Concurrency: new(9)}}}, want: 3},
		{name: "an engine caps GOMAXPROCS", cfg: Configuration{EngineName: "ci", Engines: map[string]Engine{"ci": {Concurrency: new(1)}}}, want: 1},
		{name: "another engine is ignored", cfg: Configuration{Execution: Execution{Concurrency: 3}, EngineName: "ci", Engines: map[string]Engine{"other": {Concurrency: new(1)}}}, want: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := tt.cfg

			// Act
			got := cfg.Concurrency()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
