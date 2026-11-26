package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var gitlab = Repository{Kind: KindGitLab, URL: "https://gitlab.local", Token: "t"}

func TestRepositoryValidate(t *testing.T) {
	tests := []struct {
		name       string
		repository Repository
		wantMsg    []string
	}{
		{name: "none configured"},
		{name: "a gitlab repository", repository: gitlab},
		{name: "a github repository without url", repository: Repository{Kind: KindGitHub}},
		{name: "an unknown kind", repository: Repository{Kind: "bitbucket"}, wantMsg: []string{`repository: kind "bitbucket" is not gitlab or github`}},
		{
			name:       "a user and password in the url",
			repository: Repository{Kind: KindGitLab, URL: "https://oauth2:" + secretPwd + "@gitlab.local"},
			wantMsg:    []string{"repository.url: holds credentials: set repository.token"},
		},
		{
			name:       "a token as the url's user",
			repository: Repository{Kind: KindGitHub, URL: "https://" + secretPwd + "@github.local"},
			wantMsg:    []string{"repository.url: holds credentials: set repository.token"},
		},
		{
			name:       "a url that does not parse is not quoted",
			repository: Repository{Kind: KindGitLab, URL: "https://gitlab local/" + secretPwd},
			wantMsg:    []string{"repository.url: not a URL"},
		},
		{
			name:       "every problem at once",
			repository: Repository{Kind: "bitbucket", URL: "https://u:" + secretPwd + "@bitbucket.local"},
			wantMsg:    []string{`repository: kind "bitbucket" is not gitlab or github`, "repository.url: holds credentials"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := tt.repository

			// Act
			err := r.validate()

			// Assert
			if len(tt.wantMsg) == 0 {
				require.NoError(t, err)
				return
			}
			for _, want := range tt.wantMsg {
				require.ErrorContains(t, err, want)
			}
			assert.NotContains(t, err.Error(), secretPwd)
		})
	}
}
