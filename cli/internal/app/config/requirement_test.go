package config

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const tokenRequired = "repository: a token is required: set repository.token, --repository-token or the REPOSITORY_TOKEN environment variable"

func TestCredentials(t *testing.T) {
	tests := []struct {
		name       string
		repository Repository
		engines    map[string]Engine
		wantErr    string
	}{
		{name: "nothing configured"},
		{name: "a repository with its token", repository: gitlab},
		{name: "a repository without token", repository: Repository{Kind: KindGitLab, URL: "https://gitlab.local"}, wantErr: tokenRequired},
		{name: "an argo-workflows engine needs no token", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := Configuration{Repository: tt.repository, Engines: tt.engines}

			// Act
			err := Credentials(cfg)

			// Assert
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestConfigurationRequire(t *testing.T) {
	errA, errB := errors.New("a is missing"), errors.New("b is missing")
	failing := func(err error) Requirement { return func(Configuration) error { return err } }
	tests := []struct {
		name    string
		cfg     Configuration
		needs   []Requirement
		wantErr []string
	}{
		{name: "no requirement"},
		{name: "every requirement met", needs: []Requirement{failing(nil), Credentials}, cfg: Configuration{Repository: gitlab}},
		{name: "a failing requirement", needs: []Requirement{failing(errA)}, wantErr: []string{"config: invalid: a is missing"}},
		{name: "every failure is reported", needs: []Requirement{failing(errA), failing(nil), failing(errB)}, wantErr: []string{"a is missing", "b is missing"}},
		{name: "credentials keep their message", needs: []Requirement{Credentials}, cfg: Configuration{Repository: Repository{Kind: KindGitHub}}, wantErr: []string{"config: invalid: " + tokenRequired}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.cfg.Require(tt.needs...)

			// Assert
			if len(tt.wantErr) == 0 {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrInvalid)
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}
