package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
