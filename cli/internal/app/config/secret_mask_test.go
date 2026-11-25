package config

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecretMask(t *testing.T) {
	tests := []struct {
		name string
		cfg  Configuration
		text string
		want string
	}{
		{
			name: "the repository's token",
			cfg:  Configuration{Repository: Repository{Token: "glpat-repository"}},
			text: "gitlab: token glpat-repository refused",
			want: "gitlab: token *** refused",
		},
		{
			name: "an engine's token",
			cfg:  Configuration{Engines: map[string]Engine{"argo": {Token: "argo-token-1"}}},
			text: "argo: Bearer argo-token-1: unauthorized",
			want: "argo: Bearer ***: unauthorized",
		},
		{
			name: "the proxy's password",
			cfg:  Configuration{HTTP: HTTP{Proxy: Proxy{Password: "proxy-pass"}}},
			text: "proxyconnect: http://user:proxy-pass@proxy",
			want: "proxyconnect: http://user:***@proxy",
		},
		{
			name: "a server's password, token and header value",
			cfg: Configuration{HTTP: HTTP{Servers: map[string]Server{
				"nexus": {Security: Security{Password: "nexus-pass"}},
				"api":   {Security: Security{Token: "api-token"}},
				"cdn":   {Security: Security{Value: "header-value"}},
			}}},
			text: "nexus-pass, api-token, header-value",
			want: "***, ***, ***",
		},
		{
			name: "a plugin's settings, nested in maps and lists",
			cfg: Configuration{Plugins: map[string]Plugin{"vault": {Settings: map[string]any{
				"token": "vault-token",
				"auth":  map[string]any{"password": "vault-pass", "keys": []any{"key-one", 42, true}},
			}}}},
			text: "vault-token, vault-pass, key-one",
			want: "***, ***, ***",
		},
		{
			name: "a plugin's setting that is not a string is not masked, however long",
			cfg:  Configuration{Plugins: map[string]Plugin{"vault": {Settings: map[string]any{"pin": 20241125, "ratio": 1234.5678}}}},
			text: "pin 20241125 ratio 1234.5678",
			want: "pin 20241125 ratio 1234.5678",
		},
		{
			name: "a plugin's setting under six characters is not masked",
			cfg:  Configuration{Plugins: map[string]Plugin{"vault": {Settings: map[string]any{"region": "eu-1"}}}},
			text: "region eu-1",
			want: "region eu-1",
		},
		{
			name: "every occurrence",
			cfg:  Configuration{Repository: Repository{Token: "abcdef"}},
			text: "abcdef and abcdef again",
			want: "*** and *** again",
		},
		{
			name: "a secret inside a longer one masks the longer one whole",
			cfg:  Configuration{Repository: Repository{Token: "abcdef"}, Engines: map[string]Engine{"argo": {Token: "abcdefgh"}}},
			text: "abcdefgh",
			want: "***",
		},
		{
			name: "a value of six characters is masked",
			cfg:  Configuration{Repository: Repository{Token: "123456"}},
			text: "token 123456",
			want: "token ***",
		},
		{
			name: "a value under six characters is not",
			cfg:  Configuration{Repository: Repository{Token: "12345"}},
			text: "token 12345",
			want: "token 12345",
		},
		{
			name: "no secret, no change",
			cfg:  Configuration{},
			text: "gitlab: refused",
			want: "gitlab: refused",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			mask := NewSecretMask(tt.cfg)

			// Act
			got := mask.Mask(tt.text)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSecretMaskMaskError(t *testing.T) {
	errSentinel := errors.New("refused")
	tests := []struct {
		name    string
		err     error
		wantErr error
		wantMsg string
	}{
		{name: "no error", err: nil, wantErr: nil},
		{name: "an error with no secret", err: fmt.Errorf("gitlab: %w", errSentinel), wantErr: errSentinel, wantMsg: "gitlab: refused"},
		{name: "an error with a secret still wraps it", err: fmt.Errorf("gitlab: token glpat-repository: %w", errSentinel), wantErr: errSentinel, wantMsg: "gitlab: token ***: refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			mask := NewSecretMask(Configuration{Repository: Repository{Token: "glpat-repository"}})

			// Act
			err := mask.MaskError(tt.err)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestSecretMaskMaskErrorKeepsAnUnchangedError(t *testing.T) {
	// Arrange
	err := errors.New("gitlab: refused")
	mask := NewSecretMask(Configuration{Repository: Repository{Token: "glpat-repository"}})

	// Act
	got := mask.MaskError(err)

	// Assert
	assert.Same(t, err, got)
}
