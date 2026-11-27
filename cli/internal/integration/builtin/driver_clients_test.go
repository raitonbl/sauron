package builtin

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewGitlabClient(t *testing.T) {
	tests := []struct {
		name       string
		repository config.Repository
		wantURL    string
		wantMsg    string
	}{
		{name: "gitlab.com", repository: config.Repository{Kind: config.KindGitLab, Token: "t"}, wantURL: "https://gitlab.com/api/v4/"},
		{name: "a self-hosted GitLab", repository: config.Repository{Kind: config.KindGitLab, URL: "https://gitlab.local", Token: "t"}, wantURL: "https://gitlab.local/api/v4/"},
		{name: "a malformed url", repository: config.Repository{Kind: config.KindGitLab, URL: "://gitlab", Token: "t"}, wantMsg: "builtin: gitlab client"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Repository: tt.repository}
			hc := &http.Client{Transport: http.DefaultTransport}

			// Act
			client, err := newGitlabClient(cfg, hc)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantURL, client.BaseURL().String())
			assert.NotNil(t, client.HTTPClient().CheckRedirect, "the redirect policy keeps the token on GitLab's host")
			assert.Equal(t, hc.Transport, client.HTTPClient().Transport, "the graph's transport is shared")
		})
	}
}

func TestNewGithubClient(t *testing.T) {
	tests := []struct {
		name       string
		repository config.Repository
		wantURL    string
		wantMsg    string
	}{
		{name: "no url", repository: config.Repository{Kind: config.KindGitHub, Token: "t"}, wantURL: "https://api.github.com/"},
		{name: "github.com", repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.com", Token: "t"}, wantURL: "https://api.github.com/"},
		{name: "api.github.com", repository: config.Repository{Kind: config.KindGitHub, URL: "https://api.github.com/", Token: "t"}, wantURL: "https://api.github.com/"},
		{name: "GitHub Enterprise", repository: config.Repository{Kind: config.KindGitHub, URL: "https://github.acme.local", Token: "t"}, wantURL: "https://github.acme.local/api/v3/"},
		{name: "a malformed url", repository: config.Repository{Kind: config.KindGitHub, URL: "://github", Token: "t"}, wantMsg: "builtin: github"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := config.Configuration{Repository: tt.repository}

			// Act
			client, err := newGithubClient(cfg, &http.Client{})

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantURL, client.BaseURL())
		})
	}
}
