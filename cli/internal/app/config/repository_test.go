package config

import (
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var gitlab = Repository{Kind: KindGitLab, URL: "https://gitlab.local", Token: "t"}

func TestConfigurationValidate(t *testing.T) {
	tests := []struct {
		name       string
		repository Repository
		engines    map[string]Engine
		wantErr    string
	}{
		{name: "nothing configured"},
		{name: "a repository and its CI", repository: gitlab, engines: map[string]Engine{"ci": {Ref: RefRepository}}},
		{name: "a github repository without url", repository: Repository{Kind: KindGitHub, Token: "t"}},
		{name: "an argo-workflows engine", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}}},
		{name: "an argo-workflows engine with a token", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Token: "t"}}},
		{name: "an unknown repository kind", repository: Repository{Kind: "bitbucket", Token: "t"}, wantErr: `repository: kind "bitbucket" is not gitlab or github`},
		{name: "a repository without kind", repository: Repository{URL: "https://gitlab.local", Token: "t"}, wantErr: `repository: kind "" is not gitlab or github`},
		{name: "a repository without token is structurally fine", repository: Repository{Kind: KindGitLab}},
		{name: "an engine without kind", repository: gitlab, engines: map[string]Engine{"x": {}}, wantErr: `engine "x": a kind or $ref: repository is required`},
		{name: "the repository's CI by kind", repository: gitlab, engines: map[string]Engine{"x": {Kind: KindGitLab}}, wantErr: `engine "x": kind gitlab is the repository's own CI: write $ref: repository`},
		{name: "an unknown engine kind", engines: map[string]Engine{"x": {Kind: "jenkins"}}, wantErr: `engine "x": unknown kind "jenkins"`},
		{
			name:    "argo-workflows without its keys",
			engines: map[string]Engine{"x": {Kind: KindArgoWorkflows}},
			wantErr: "engine \"x\": url is required: the address of the Argo Server\nnamespace is required: the namespace of the workflow templates\nrefParameter is required",
		},
		{
			name:    "argo-workflows with an unknown key",
			engines: map[string]Engine{"x": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Unknown: map[string]any{"refParam": "x", "nameSpace": "ci"}}},
			wantErr: `engine "x": unknown keys nameSpace, refParam`,
		},
		{name: "a $ref to something else", repository: gitlab, engines: map[string]Engine{"x": {Ref: "engines.y"}}, wantErr: `engine "x": $ref "engines.y": only repository is supported`},
		{
			name:       "a $ref beside other keys",
			repository: gitlab,
			engines:    map[string]Engine{"x": {Ref: RefRepository, Kind: KindGitLab, URL: "u", Namespace: "ci", Token: "t", RefParameter: "r", Unknown: map[string]any{"color": "red"}}},
			wantErr:    `engine "x": $ref: repository takes no other key, found color, kind, namespace, refParameter, token, url`,
		},
		{name: "the default engine", repository: gitlab, engines: map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref"}}},
		{
			name:       "two default engines",
			repository: gitlab,
			engines:    map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": {Kind: KindArgoWorkflows, URL: "https://argo.local", Namespace: "ci", RefParameter: "git-ref", Default: true}},
			wantErr:    "engines argo, ci are all default: mark at most one default: true",
		},
		{name: "a $ref with no repository", engines: map[string]Engine{"x": {Ref: RefRepository}}, wantErr: `engine "x": $ref: repository, but the configuration names no repository`},
		{
			name:    "every problem at once",
			engines: map[string]Engine{"b": {Kind: "jenkins"}, "a": {}},
			wantErr: "config: invalid: engine \"a\": a kind or $ref: repository is required\nengine \"b\": unknown kind \"jenkins\"",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := Configuration{Repository: tt.repository, Engines: tt.engines, HTTP: HTTP{Download: Download{MaxAttempts: 1}}, Registries: Registries{Container: ContainerRegistry{Provider: ProviderDocker}}}

			// Act
			err := cfg.validate(afero.NewMemMapFs(), "SAURON")

			// Assert
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrInvalid)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestEngineIsRepository(t *testing.T) {
	tests := []struct {
		name   string
		engine Engine
		want   bool
	}{
		{"the repository's CI", Engine{Ref: RefRepository}, true},
		{"a separate engine", Engine{Kind: KindArgoWorkflows}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e := tt.engine

			// Act
			got := e.IsRepository()

			// Assert
			assert.Equal(t, tt.want, got)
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
		wantErr string
	}{
		{name: "no engine"},
		{name: "engines without a default", engines: map[string]Engine{"ci": {Ref: RefRepository}, "argo": argo}},
		{name: "a single engine is not default unless marked", engines: map[string]Engine{"ci": {Ref: RefRepository}}},
		{name: "the default", engines: map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": argo}, want: "ci"},
		{name: "--engine over the default", engines: map[string]Engine{"ci": {Ref: RefRepository, Default: true}, "argo": argo}, flag: "argo", want: "argo"},
		{name: "--engine without a default", engines: map[string]Engine{"ci": {Ref: RefRepository}, "argo": argo}, flag: "ci", want: "ci"},
		{name: "--engine names no engine", engines: map[string]Engine{"ci": {Ref: RefRepository}, "argo": argo}, flag: "jenkins", wantErr: `config: invalid: engine "jenkins" is not configured; the engines are: argo, ci`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := Configuration{Engines: tt.engines}

			// Act
			got, err := cfg.selectEngine(tt.flag)

			// Assert
			if tt.wantErr != "" {
				require.ErrorIs(t, err, ErrInvalid)
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
