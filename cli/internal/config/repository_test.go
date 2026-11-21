package config

import (
	"testing"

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
		{name: "an argo-workflows engine", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows, RefParameter: "git-ref"}}},
		{name: "an unknown repository kind", repository: Repository{Kind: "bitbucket", Token: "t"}, wantErr: `repository: kind "bitbucket" is not gitlab or github`},
		{name: "a repository without kind", repository: Repository{URL: "https://gitlab.local", Token: "t"}, wantErr: `repository: kind "" is not gitlab or github`},
		{name: "a repository without token", repository: Repository{Kind: KindGitLab}, wantErr: "repository: a token is required"},
		{name: "an engine without kind", repository: gitlab, engines: map[string]Engine{"x": {}}, wantErr: `engine "x": a kind or $ref: repository is required`},
		{name: "the repository's CI by kind", repository: gitlab, engines: map[string]Engine{"x": {Kind: KindGitLab}}, wantErr: `engine "x": kind gitlab is the repository's own CI: write $ref: repository`},
		{name: "an unknown engine kind", engines: map[string]Engine{"x": {Kind: "jenkins"}}, wantErr: `engine "x": unknown kind "jenkins"`},
		{name: "argo-workflows without refParameter", engines: map[string]Engine{"x": {Kind: KindArgoWorkflows}}, wantErr: `engine "x": refParameter is required`},
		{name: "a $ref to something else", repository: gitlab, engines: map[string]Engine{"x": {Ref: "engines.y"}}, wantErr: `engine "x": $ref "engines.y": only repository is supported`},
		{
			name:       "a $ref beside other keys",
			repository: gitlab,
			engines:    map[string]Engine{"x": {Ref: RefRepository, Kind: KindGitLab, Settings: map[string]any{"namespace": "ci"}}},
			wantErr:    `engine "x": $ref: repository takes no other key, found kind, namespace`,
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
			cfg := Configuration{Repository: tt.repository, Engines: tt.engines}

			// Act
			err := cfg.validate()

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
