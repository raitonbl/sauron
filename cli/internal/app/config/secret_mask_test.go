package config

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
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
			name: "a plugin's settings are not masked, whatever they hold",
			cfg: Configuration{Plugins: map[string]Plugin{"vault": {Settings: map[string]any{
				"token": "vault-token",
				"auth":  map[string]any{"password": "vault-pass", "keys": []any{"key-one"}},
			}}}},
			text: "vault-token, vault-pass, key-one",
			want: "vault-token, vault-pass, key-one",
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
			name: "a short value is masked",
			cfg:  Configuration{Repository: Repository{Token: "12345"}},
			text: "token 12345",
			want: "token ***",
		},
		{
			name: "an empty value masks nothing",
			cfg:  Configuration{Repository: Repository{Token: ""}},
			text: "token",
			want: "token",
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

func TestSecretMaskMaskErrorMasksAMismatch(t *testing.T) {
	tests := []struct {
		name         string
		err          error
		wantMsg      string
		wantMismatch []string
	}{
		{
			name:         "a secret in the values only",
			err:          &step.MismatchError{Expected: "glpat-repository", Actual: "other", Err: errors.New("the token differs")},
			wantMsg:      "the token differs",
			wantMismatch: []string{"***", "other"},
		},
		{
			name:         "a secret in the values and the reason, wrapped",
			err:          fmt.Errorf("gitlab: %w", &step.MismatchError{Expected: "a", Actual: "glpat-repository", Err: errors.New("got glpat-repository")}),
			wantMsg:      "gitlab: got ***",
			wantMismatch: []string{"a", "***"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			mask := NewSecretMask(Configuration{Repository: Repository{Token: "glpat-repository"}})

			// Act
			err := mask.MaskError(tt.err)

			// Assert
			assert.EqualError(t, err, tt.wantMsg)
			mismatch, ok := errors.AsType[*step.MismatchError](err)
			require.True(t, ok)
			assert.Equal(t, tt.wantMismatch, []string{mismatch.Expected, mismatch.Actual})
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

func TestSecretMaskAdd(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Configuration
		secrets []string
		text    string
		want    string
	}{
		{name: "a secret added after construction", secrets: []string{"vault-token"}, text: "Bearer vault-token", want: "Bearer ***"},
		{name: "beside the configuration's", cfg: Configuration{Repository: Repository{Token: "glpat-repository"}}, secrets: []string{"vault-token"}, text: "glpat-repository, vault-token", want: "***, ***"},
		{name: "a short secret is added", secrets: []string{"12345"}, text: "pin 12345", want: "pin ***"},
		{name: "an empty secret is not added", secrets: []string{""}, text: "pin", want: "pin"},
		{name: "a secret added twice is masked once", secrets: []string{"vault-token", "vault-token"}, text: "vault-token", want: "***"},
		{name: "an added secret that holds a configured one masks whole", cfg: Configuration{Repository: Repository{Token: "abcdef"}}, secrets: []string{"abcdefgh"}, text: "abcdefgh abcdef", want: "*** ***"},
		{name: "an added secret inside a configured one leaves it whole", cfg: Configuration{Repository: Repository{Token: "abcdefgh"}}, secrets: []string{"abcdef"}, text: "abcdefgh abcdef", want: "*** ***"},
		{name: "nothing added, nothing changes", text: "vault-token", want: "vault-token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			mask := NewSecretMask(tt.cfg)

			// Act
			mask.Add(tt.secrets...)

			// Assert
			assert.Equal(t, tt.want, mask.Mask(tt.text))
		})
	}
}

func TestSecretMaskZeroValueTakesAdditions(t *testing.T) {
	// Arrange
	var mask SecretMask
	before := mask.Mask("vault-token")

	// Act
	mask.Add("vault-token")

	// Assert
	assert.Equal(t, "vault-token", before)
	assert.Equal(t, "***", mask.Mask("vault-token"))
}

func TestSecretMaskAddWhileMasking(t *testing.T) {
	// Arrange
	mask := NewSecretMask(Configuration{Repository: Repository{Token: "glpat-repository"}})
	secrets := make([]string, 50)
	for i := range secrets {
		secrets[i] = fmt.Sprintf("secret-%03d", i)
	}
	text := "glpat-repository " + strings.Join(secrets, " ")
	var wg sync.WaitGroup

	// Act
	for range 4 {
		wg.Go(func() {
			for range 200 {
				assert.NotContains(t, mask.Mask(text), "glpat-repository")
			}
		})
	}
	for _, s := range secrets {
		wg.Go(func() { mask.Add(s) })
	}
	wg.Wait()

	// Assert
	assert.Equal(t, strings.TrimSpace(strings.Repeat("*** ", len(secrets)+1)), mask.Mask(text))
}
