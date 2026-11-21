package builtin

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/app/config"
)

func TestNewGitlabClient(t *testing.T) {
	tests := []struct {
		name       string
		repository config.Repository
		wantURL    string // "": no client
		wantErr    bool
	}{
		{name: "no repository"},
		{name: "a GitHub repository", repository: config.Repository{Kind: config.KindGitHub, Token: "t"}},
		{name: "gitlab.com", repository: config.Repository{Kind: config.KindGitLab, Token: "t"}, wantURL: "https://gitlab.com/api/v4/"},
		{name: "a self-hosted GitLab", repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "t"}, wantURL: "https://gitlab.local/api/v4/"},
		{name: "a malformed url", repository: config.Repository{Kind: config.KindGitLab, URL: "://gitlab", Token: "t"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Repository: tt.repository}

			// Act
			out, err := newGitlabClient(cfg, &http.Client{})

			// Assert
			if tt.wantErr {
				assert.ErrorContains(t, err, "builtin: gitlab client")
				return
			}
			require.NoError(t, err)
			if tt.wantURL == "" {
				assert.Nil(t, out.Client)
				return
			}
			require.NotNil(t, out.Client)
			assert.Equal(t, tt.wantURL, out.Client.BaseURL().String())
		})
	}
}

func TestNewGithubClient(t *testing.T) {
	tests := []struct {
		name       string
		repository config.Repository
		wantURL    string // "": no client
		wantErr    bool
	}{
		{name: "no repository"},
		{name: "a GitLab repository", repository: config.Repository{Kind: config.KindGitLab, Token: "t"}},
		{name: "no url", repository: config.Repository{Kind: config.KindGitHub, Token: "t"}, wantURL: "https://api.github.com/"},
		{name: "github.com", repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.com", Token: "t"}, wantURL: "https://api.github.com/"},
		{name: "api.github.com", repository: config.Repository{Kind: config.KindGitHub, URL: "https://api.github.com/", Token: "t"}, wantURL: "https://api.github.com/"},
		{name: "GitHub Enterprise", repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.acme.local", Token: "t"}, wantURL: "https://github.acme.local/api/v3/"},
		{name: "a malformed url", repository: config.Repository{Kind: config.KindGitHub, URL: "://github", Token: "t"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Repository: tt.repository}

			// Act
			out, err := newGithubClient(cfg, &http.Client{})

			// Assert
			if tt.wantErr {
				assert.ErrorContains(t, err, "builtin: github")
				return
			}
			require.NoError(t, err)
			if tt.wantURL == "" {
				assert.Nil(t, out.Client)
				return
			}
			require.NotNil(t, out.Client)
			assert.Equal(t, tt.wantURL, out.Client.BaseURL())
		})
	}
}
