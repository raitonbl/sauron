package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io/fs"
	"math/big"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	caFile    = "ca.pem"
	notPEM    = "not-pem.txt"
	secretPwd = "s3cr3t-password"
)

// newCertificate returns a self-signed certificate, PEM-encoded.
func newCertificate(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "sauron"}, NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// httpDir writes a CA file and a file that is not PEM under a new temporary directory and
// returns it.
func httpDir(t *testing.T) string {
	t.Helper()
	return writeFiles(t, map[string]string{caFile: string(newCertificate(t)), notPEM: "hello"})
}

func TestHTTPValidate(t *testing.T) {
	valid := HTTP{Download: Download{Retry: Retry{MaxAttempts: 1}}}
	with := func(change func(*HTTP)) HTTP {
		h := valid
		change(&h)
		return h
	}
	server := func(url string, security Security) func(*HTTP) {
		return func(h *HTTP) { h.Servers = map[string]Server{"nexus": {URL: url, Security: security}} }
	}
	tests := []struct {
		name       string
		http       HTTP
		repository Repository
		wantMsg    []string
		wantIs     error
	}{
		{name: "nothing set but the attempts", http: valid},
		{name: "a readable CA file", http: with(func(h *HTTP) { h.TLS.CAFile = caFile })},
		{name: "a CA file that is not there", http: with(func(h *HTTP) { h.TLS.CAFile = "absent.pem" }), wantMsg: []string{`http.tls.ca_file "absent.pem": open absent.pem`}, wantIs: fs.ErrNotExist},
		{name: "a CA file that is not PEM", http: with(func(h *HTTP) { h.TLS.CAFile = notPEM }), wantMsg: []string{`http.tls.ca_file "not-pem.txt": holds no PEM certificate`}},
		{name: "an http proxy", http: with(func(h *HTTP) {
			h.Proxy = Proxy{URL: "http://proxy.local:3128", Username: "u", Password: secretPwd, NoProxy: []string{".local"}}
		})},
		{name: "an https proxy", http: with(func(h *HTTP) { h.Proxy.URL = "https://proxy.local" })},
		{name: "a socks5 proxy", http: with(func(h *HTTP) { h.Proxy.URL = "socks5://proxy.local:1080" })},
		{name: "a relative proxy", http: with(func(h *HTTP) { h.Proxy.URL = "proxy.local:3128" }), wantMsg: []string{`http.proxy.url "proxy.local:3128": not an absolute http, https or socks5 URL`}},
		{name: "a proxy of another scheme", http: with(func(h *HTTP) { h.Proxy.URL = "ftp://proxy.local" }), wantMsg: []string{`http.proxy.url "ftp://proxy.local": not an absolute http, https or socks5 URL`}},
		{name: "a proxy without host", http: with(func(h *HTTP) { h.Proxy.URL = "http://" }), wantMsg: []string{`http.proxy.url "http://": not an absolute http, https or socks5 URL`}},
		{name: "a proxy that does not parse", http: with(func(h *HTTP) { h.Proxy.URL = "http://a b" }), wantMsg: []string{`http.proxy.url: not an absolute http, https or socks5 URL`}},
		{name: "credentials in the proxy URL", http: with(func(h *HTTP) { h.Proxy.URL = "http://u:" + secretPwd + "@proxy.local" }), wantMsg: []string{"http.proxy.url: holds credentials: set http.proxy.username and http.proxy.password"}},
		{name: "proxy credentials without a proxy", http: with(func(h *HTTP) { h.Proxy.Username = "u" }), wantMsg: []string{"http.proxy: username, password and no_proxy need http.proxy.url"}},
		{name: "no attempt", http: HTTP{}, wantMsg: []string{"http.download.max_attempts 0: at least 1"}},
		{name: "a basic server", http: with(server("https://nexus.local/repository/", Security{Type: SecurityBasic, Username: "u", Password: secretPwd}))},
		{name: "a bearer server", http: with(server("https://nexus.local", Security{Type: SecurityBearer, Token: secretPwd}))},
		{name: "a header server", http: with(server("https://nexus.local", Security{Type: SecurityHeader, Header: "X-Api-Key", Value: secretPwd}))},
		{name: "a netrc server", http: with(server("https://nexus.local", Security{Type: SecurityNetrc}))},
		{name: "a maven server", http: with(server("https://nexus.local/repository/maven-public/", Security{Type: SecurityMaven, Server: "nexus-releases"}))},
		{name: "a maven server without its settings.xml id", http: with(server("https://nexus.local", Security{Type: SecurityMaven})), wantMsg: []string{`http.servers "nexus": security maven needs server: the id of a <server> in settings.xml`}},
		{name: "a repository server on gitlab", http: with(server("https://gitlab.local/api/", Security{Type: SecurityRepository})), repository: gitlab},
		{name: "a repository server on github", http: with(server("https://api.github.com", Security{Type: SecurityRepository})), repository: Repository{Kind: KindGitHub, Token: "t"}},
		{name: "a repository server without repository", http: with(server("https://gitlab.local", Security{Type: SecurityRepository})), wantMsg: []string{`http.servers "nexus": security repository needs a gitlab or github repository`}},
		{name: "a relative server URL", http: with(server("nexus.local", Security{Type: SecurityNetrc})), wantMsg: []string{`http.servers "nexus": url "nexus.local": not an absolute http or https URL`}},
		{name: "no server URL", http: with(server("", Security{Type: SecurityNetrc})), wantMsg: []string{`http.servers "nexus": url "": not an absolute http or https URL`}},
		{name: "credentials in a server URL", http: with(server("https://u:"+secretPwd+"@nexus.local", Security{Type: SecurityNetrc})), wantMsg: []string{`http.servers "nexus": url: holds credentials: set them under security`}},
		{name: "no security type", http: with(server("https://nexus.local", Security{})), wantMsg: []string{`http.servers "nexus": security type "" is not basic, bearer, header, repository, netrc or maven`}},
		{name: "an unknown security type", http: with(server("https://nexus.local", Security{Type: "oauth"})), wantMsg: []string{`http.servers "nexus": security type "oauth" is not basic, bearer, header, repository, netrc or maven`}},
		{name: "basic without its secrets: a credential, not shape", http: with(server("https://nexus.local", Security{Type: SecurityBasic}))},
		{name: "bearer without its token: a credential, not shape", http: with(server("https://nexus.local", Security{Type: SecurityBearer}))},
		{name: "header without its value: a credential, not shape", http: with(server("https://nexus.local", Security{Type: SecurityHeader, Header: "X-Api-Key"}))},
		{name: "header without its name", http: with(server("https://nexus.local", Security{Type: SecurityHeader, Value: secretPwd})), wantMsg: []string{`http.servers "nexus": security header needs header`}},
		{
			name:    "every failure is reported",
			http:    HTTP{TLS: TLS{CAFile: notPEM}, Proxy: Proxy{URL: "ftp://p"}},
			wantMsg: []string{"http.tls.ca_file", "http.proxy.url", "http.download.max_attempts"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Chdir(httpDir(t))

			// Act
			err := tt.http.validate(tt.repository)

			// Assert
			if len(tt.wantMsg) == 0 {
				require.NoError(t, err)
				return
			}
			for _, want := range tt.wantMsg {
				assert.ErrorContains(t, err, want)
			}
			if tt.wantIs != nil {
				assert.ErrorIs(t, err, tt.wantIs)
			}
			assert.NotContains(t, err.Error(), secretPwd)
		})
	}
}

func TestTLSAppendCA(t *testing.T) {
	dir := httpDir(t)
	tests := []struct {
		name    string
		caFile  string
		want    bool
		wantErr error
	}{
		{name: "a certificate is added to the pool", caFile: filepath.Join(dir, caFile), want: true},
		{name: "a file that is not PEM adds none", caFile: filepath.Join(dir, notPEM)},
		{name: "a file that is not there", caFile: filepath.Join(dir, "absent.pem"), wantErr: fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			pool := x509.NewCertPool()

			// Act
			got, err := TLS{CAFile: tt.caFile}.AppendCA(pool)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, !tt.want, pool.Equal(x509.NewCertPool()))
		})
	}
}

func TestOneOf(t *testing.T) {
	tests := []struct {
		name    string
		allowed []string
		wantMsg string
	}{
		{name: "one", allowed: []string{"a"}, wantMsg: `kind "x" is not a`},
		{name: "two", allowed: []string{"a", "b"}, wantMsg: `kind "x" is not a or b`},
		{name: "three", allowed: []string{"a", "b", "c"}, wantMsg: `kind "x" is not a, b or c`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := oneOf("kind", "x", tt.allowed...)

			// Assert
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}
