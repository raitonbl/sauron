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
				"execution": map[string]any{
					"concurrency":            0,
					"scenario_timeout":       "0s",
					"post_execution_cleanup": map[string]any{"enabled": false},
					"commands":               map[string]any{"max_output": int64(0)},
				},
				"registries": map[string]any{
					"container": map[string]any{"pull_wait": "0s"},
					"maven":     map[string]any{"pull_wait": "0s"},
					"npm":       map[string]any{"pull_wait": "0s"},
				},
			},
		},
		{
			name: "empty values are left out",
			cfg: Configuration{
				Repository: Repository{Kind: KindGitLab, URL: "https://gitlab.local"},
				Engines:    map[string]Engine{"ci": {Ref: RefRepository}},
				Registries: Registries{Container: ContainerRegistry{Provider: ProviderDocker}},
			},
			want: map[string]any{
				"repository": map[string]any{"kind": "gitlab", "url": "https://gitlab.local"},
				"engines":    map[string]any{"ci": map[string]any{"$ref": "repository"}},
				"execution": map[string]any{
					"concurrency":            0,
					"scenario_timeout":       "0s",
					"post_execution_cleanup": map[string]any{"enabled": false},
					"commands":               map[string]any{"max_output": int64(0)},
				},
				"registries": map[string]any{
					"container": map[string]any{"provider": "docker", "pull_wait": "0s"},
					"maven":     map[string]any{"pull_wait": "0s"},
					"npm":       map[string]any{"pull_wait": "0s"},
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
					"gitlab-ci": map[string]any{"$ref": "repository"},
					"argo-prod": map[string]any{"kind": "argo-workflows", "url": "https://argo.local", "namespace": "ci", "refParameter": "git-ref"},
				},
				"execution": map[string]any{
					"concurrency":            1,
					"scenario_timeout":       "30m0s",
					"post_execution_cleanup": map[string]any{"enabled": true},
					"commands":               map[string]any{"environment": []string{"JAVA_HOME"}, "max_output": int64(1 << 20)},
				},
				"registries": map[string]any{
					"container": map[string]any{"provider": "docker", "pull_wait": "0s"},
					"maven":     map[string]any{"server": "nexus", "pull_wait": "1m0s"},
					"npm":       map[string]any{"pull_wait": "0s"},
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

func TestConfigurationPublicWithEmpty(t *testing.T) {
	// Arrange
	cfg := Configuration{Engines: map[string]Engine{"ci": {Ref: RefRepository}}}

	// Act
	got := cfg.PublicWithEmpty()

	// Assert
	assert.Equal(t, map[string]any{
		"repository": map[string]any{"kind": "", "url": ""},
		"engines":    map[string]any{"ci": map[string]any{"kind": "", "url": "", "namespace": "", "refParameter": "", "$ref": "repository"}},
		"execution": map[string]any{
			"concurrency":            0,
			"scenario_timeout":       "0s",
			"post_execution_cleanup": map[string]any{"enabled": false},
			"commands":               map[string]any{"environment": []string{}, "max_output": int64(0)},
		},
		"registries": Registries{}.public(),
	}, got)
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

func TestConfigurationValidate(t *testing.T) {
	tests := []struct {
		name       string
		repository Repository
		engines    map[string]Engine
		wantMsg    string
	}{
		{name: "nothing configured"},
		{name: "an engine capped at one scenario", repository: gitlab, engines: map[string]Engine{"ci": {Ref: RefRepository, Concurrency: new(1)}}},
		{name: "an argo-workflows engine capped at one scenario", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Concurrency: new(1)}}},
		{name: "an engine capped at none", repository: gitlab, engines: map[string]Engine{"ci": {Ref: RefRepository, Concurrency: new(0)}}, wantMsg: `engine "ci": concurrency 0: at least 1`},
		{name: "an engine capped below none", engines: map[string]Engine{"x": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Concurrency: new(-2)}}, wantMsg: `engine "x": concurrency -2: at least 1`},
		{name: "a repository and its CI", repository: gitlab, engines: map[string]Engine{"ci": {Ref: RefRepository}}},
		{name: "a github repository without url", repository: Repository{Kind: KindGitHub, Token: "t"}},
		{name: "an argo-workflows engine", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}}},
		{name: "an argo-workflows engine with a token", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Token: "t"}}},
		{name: "an unknown repository kind", repository: Repository{Kind: "bitbucket", Token: "t"}, wantMsg: `repository: kind "bitbucket" is not gitlab or github`},
		{name: "a repository without kind", repository: Repository{URL: "https://gitlab.local", Token: "t"}, wantMsg: `repository: kind "" is not gitlab or github`},
		{name: "a repository without token is structurally fine", repository: Repository{Kind: KindGitLab}},
		{name: "an engine without kind", repository: gitlab, engines: map[string]Engine{"x": {}}, wantMsg: `engine "x": a kind or $ref: repository is required`},
		{name: "the repository's CI by kind", repository: gitlab, engines: map[string]Engine{"x": {Kind: KindGitLab}}, wantMsg: `engine "x": kind gitlab is the repository's own CI: write $ref: repository`},
		{name: "an unknown engine kind", engines: map[string]Engine{"x": {Kind: "jenkins"}}, wantMsg: `engine "x": unknown kind "jenkins"`},
		{
			name:    "argo-workflows without its keys",
			engines: map[string]Engine{"x": {Kind: KindArgoWorkflows}},
			wantMsg: "engine \"x\": url is required: the address of the Argo Server\nnamespace is required: the namespace of the workflow templates\nrefParameter is required",
		},
		{
			name:    "argo-workflows with an unknown key",
			engines: map[string]Engine{"x": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Unknown: map[string]any{"refParam": "x", "nameSpace": "ci"}}},
			wantMsg: `engine "x": unknown keys nameSpace, refParam`,
		},
		{name: "a $ref to something else", repository: gitlab, engines: map[string]Engine{"x": {Ref: "engines.y"}}, wantMsg: `engine "x": $ref "engines.y": only repository is supported`},
		{
			name:       "a $ref beside other keys",
			repository: gitlab,
			engines:    map[string]Engine{"x": {Ref: RefRepository, Kind: KindGitLab, URL: "u", Namespace: "ci", Token: "t", RefParameter: "r", Unknown: map[string]any{"color": "red"}}},
			wantMsg:    `engine "x": $ref: repository takes no other key, found color, kind, namespace, refParameter, token, url`,
		},
		{name: "the default engine", repository: gitlab, engines: map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}}},
		{
			name:       "two default engines",
			repository: gitlab,
			engines:    map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Default: true}},
			wantMsg:    "engines argo, ci are all default: mark at most one default: true",
		},
		{name: "a $ref with no repository", engines: map[string]Engine{"x": {Ref: RefRepository}}, wantMsg: `engine "x": $ref: repository, but the configuration names no repository`},
		{
			name:    "every problem at once",
			engines: map[string]Engine{"b": {Kind: "jenkins"}, "a": {}},
			wantMsg: "config: invalid: engine \"a\": a kind or $ref: repository is required\nengine \"b\": unknown kind \"jenkins\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := validConfiguration()
			cfg.Repository, cfg.Engines = tt.repository, tt.engines

			// Act
			err := cfg.validate("SAURON")

			// Assert
			if tt.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestConfigurationSelectEngine(t *testing.T) {
	argo := Engine{Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}
	tests := []struct {
		name    string
		engines map[string]Engine
		flag    string
		want    string
		wantMsg string
	}{
		{name: "no engine"},
		{name: "engines without a default", engines: map[string]Engine{"ci": {Ref: RefRepository}, "argo": argo}},
		{name: "a single engine is not default unless marked", engines: map[string]Engine{"ci": {Ref: RefRepository}}},
		{name: "the default", engines: map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": argo}, want: "ci"},
		{name: "--engine over the default", engines: map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": argo}, flag: "argo", want: "argo"},
		{name: "--engine without a default", engines: map[string]Engine{"ci": {Ref: RefRepository}, "argo": argo}, flag: "ci", want: "ci"},
		{name: "--engine names no engine", engines: map[string]Engine{"ci": {Ref: RefRepository}, "argo": argo}, flag: "jenkins", wantMsg: `config: invalid: engine "jenkins" is not configured; the engines are: argo, ci`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := Configuration{Engines: tt.engines}

			// Act
			got, err := cfg.selectEngine(tt.flag)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorIs(t, err, ErrInvalid)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
