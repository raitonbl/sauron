package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEngineIsRepositoryCI(t *testing.T) {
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
			got := e.IsRepositoryCI()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEngineValidateArgoURL(t *testing.T) {
	argo := func(url string) Engine {
		return Engine{Kind: KindArgoWorkflows, URL: url, Namespace: "ci", GitRefParameter: "git-ref"}
	}
	tests := []struct {
		name    string
		engine  Engine
		wantMsg string
	}{
		{name: "an address without credentials", engine: argo("https://argo.local")},
		{name: "a user and password in the url", engine: argo("https://u:" + secretPwd + "@argo.local"), wantMsg: "url: holds credentials: set token"},
		{name: "a token as the url's user", engine: argo("https://" + secretPwd + "@argo.local"), wantMsg: "url: holds credentials: set token"},
		{name: "a url that does not parse is not quoted", engine: argo("https://argo local/" + secretPwd), wantMsg: "url: not a URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e := tt.engine

			// Act
			err := e.validate(Repository{})

			// Assert
			if tt.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}
