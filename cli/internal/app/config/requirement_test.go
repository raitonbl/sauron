package config

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const tokenRequired = "repository: a token is required: set repository.token, --repository-token or the SAURON_REPOSITORY_TOKEN environment variable"

func TestCredentials(t *testing.T) {
	tests := []struct {
		name       string
		repository Repository
		engines    map[string]Engine
		servers    map[string]Server
		wantMsg    string
	}{
		{name: "nothing configured"},
		{name: "a repository with its token", repository: gitlab},
		{name: "a repository without token", repository: Repository{Kind: KindGitLab, URL: "https://gitlab.local"}, wantMsg: tokenRequired},
		{name: "an argo-workflows engine needs no token", engines: map[string]Engine{"argo": {Kind: KindArgoWorkflows}}},
		{name: "a basic server with its secrets", servers: map[string]Server{"nexus": {Security: Security{Type: SecurityBasic, Username: "u", Password: "p"}}}},
		{name: "a bearer server with its token", servers: map[string]Server{"nexus": {Security: Security{Type: SecurityBearer, Token: "t"}}}},
		{name: "a header server with its value", servers: map[string]Server{"nexus": {Security: Security{Type: SecurityHeader, Header: "X-Api-Key", Value: "v"}}}},
		{name: "a netrc server needs no secret here", servers: map[string]Server{"nexus": {Security: Security{Type: SecurityNetrc}}}},
		{name: "a repository server needs no secret of its own", repository: gitlab, servers: map[string]Server{"gl": {Security: Security{Type: SecurityRepository}}}},
		{name: "a basic server without its secrets", servers: map[string]Server{"nexus": {Security: Security{Type: SecurityBasic}}}, wantMsg: `http.servers "nexus": security basic needs username, password`},
		{name: "a bearer server without its token", servers: map[string]Server{"nexus": {Security: Security{Type: SecurityBearer}}}, wantMsg: `http.servers "nexus": security bearer needs token`},
		{name: "a header server without its value", servers: map[string]Server{"nexus": {Security: Security{Type: SecurityHeader, Header: "X-Api-Key"}}}, wantMsg: `http.servers "nexus": security header needs value`},
		{
			name:       "every missing credential is reported, servers in name order",
			repository: Repository{Kind: KindGitLab, URL: "https://gitlab.local"},
			servers:    map[string]Server{"b": {Security: Security{Type: SecurityBearer}}, "a": {Security: Security{Type: SecurityBasic, Username: "u"}}},
			wantMsg:    tokenRequired + "\n" + `http.servers "a": security basic needs password` + "\n" + `http.servers "b": security bearer needs token`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			cfg := Configuration{EnvPrefix: "SAURON", Repository: tt.repository, Engines: tt.engines, HTTP: HTTP{Servers: tt.servers}}

			// Act
			err := Credentials(cfg)

			// Assert
			if tt.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantMsg)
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
		wantMsg []string
	}{
		{name: "no requirement"},
		{name: "every requirement met", needs: []Requirement{failing(nil), Credentials}, cfg: Configuration{Repository: gitlab}},
		{name: "a failing requirement", needs: []Requirement{failing(errA)}, wantMsg: []string{"config: invalid: a is missing"}},
		{name: "every failure is reported", needs: []Requirement{failing(errA), failing(nil), failing(errB)}, wantMsg: []string{"a is missing", "b is missing"}},
		{name: "credentials keep their message", needs: []Requirement{Credentials}, cfg: Configuration{EnvPrefix: "SAURON", Repository: Repository{Kind: KindGitHub}}, wantMsg: []string{"config: invalid: " + tokenRequired}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.cfg.Require(tt.needs...)

			// Assert
			if len(tt.wantMsg) == 0 {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, ErrInvalid)
			for _, want := range tt.wantMsg {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestEngineSelected(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Configuration
		wantMsg string
	}{
		{name: "an engine is selected", cfg: Configuration{EngineName: "ci", Engines: map[string]Engine{"ci": {Ref: RefRepository}}}},
		{name: "no engine is configured", wantMsg: "engine: none is configured: declare one under engines"},
		{
			name:    "several engines and none is default",
			cfg:     Configuration{Engines: map[string]Engine{"ci": {Ref: RefRepository}, "argo": {Kind: KindArgoWorkflows}}},
			wantMsg: "engine: argo, ci are configured and none is default: pass --engine or mark one default: true",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.cfg.Require(EngineSelected)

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
