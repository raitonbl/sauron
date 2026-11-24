package app

import (
	"encoding/base64"
	"encoding/pem"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewHTTPClient(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent.pem")
	transport := &http.Transport{}
	var seen http.RoundTripper
	tests := []struct {
		name          string
		cfg           config.Configuration
		options       []func(*http.Client)
		wantTransport func(t *testing.T, got http.RoundTripper)
		wantErr       error
		wantMsg       string
	}{
		{
			name: "a base transport without options",
			wantTransport: func(t *testing.T, got http.RoundTripper) {
				assert.IsType(t, &http.Transport{}, got)
				assert.NotSame(t, http.DefaultTransport, got, "a clone, never the shared default")
			},
		},
		{
			name:    "the members wrap the base transport",
			options: []func(*http.Client){func(c *http.Client) { seen = c.Transport; c.Transport = transport }},
			wantTransport: func(t *testing.T, got http.RoundTripper) {
				assert.IsType(t, &http.Transport{}, seen)
				assert.Same(t, transport, got)
			},
		},
		{
			name:    "a CA file that is not there",
			cfg:     config.Configuration{HTTP: config.HTTP{TLS: config.TLS{CAFile: absent}}},
			wantErr: fs.ErrNotExist,
			wantMsg: "http: tls.ca_file: open " + absent,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := struct {
				fx.In
				Config  config.Configuration
				Logger  *zap.Logger
				Options []func(*http.Client) `group:"http.client"`
			}{Config: tt.cfg, Logger: zap.NewNop(), Options: tt.options}

			// Act
			c, err := newHTTPClient(in)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			tt.wantTransport(t, c.Transport)
			assert.Zero(t, c.Timeout, "the request's ctx bounds it")
		})
	}
}

func TestNewTransportTLS(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	t.Cleanup(server.Close)
	certificate := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	dir := t.TempDir()
	caFile, empty := filepath.Join(dir, "ca.pem"), filepath.Join(dir, "empty.pem")
	require.NoError(t, os.WriteFile(caFile, certificate, 0o600))
	require.NoError(t, os.WriteFile(empty, nil, 0o600))
	tests := []struct {
		name     string
		tls      config.TLS
		wantMsg  string
		wantWarn bool
	}{
		{name: "an untrusted server", wantMsg: "certificate"},
		{name: "a server trusted through ca_file", tls: config.TLS{CAFile: caFile}},
		{name: "insecure, with a warning", tls: config.TLS{InsecureSkipVerify: true}, wantWarn: true},
		{name: "a CA file that holds no certificate", tls: config.TLS{CAFile: empty}, wantMsg: `http: tls.ca_file "` + empty + `": holds no PEM certificate`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			core, logs := observer.New(zap.WarnLevel)

			// Act
			transport, err := newTransport(config.HTTP{TLS: tt.tls}, zap.New(core))
			if err == nil {
				err = get(t, transport, server.URL)
			}

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
			} else {
				assert.NoError(t, err)
			}
			if tt.wantWarn {
				assert.Equal(t, 1, logs.FilterMessageSnippet("insecure_skip_verify").Len())
				return
			}
			assert.Zero(t, logs.Len())
		})
	}
}

// proxyEnv are the variables the environment names a proxy with.
var proxyEnv = []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "REQUEST_METHOD"}

func TestNewTransportProxy(t *testing.T) {
	const target = "http://sauron.invalid/file"
	var (
		mu   sync.Mutex
		seen []*http.Request
	)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, r)
		_, _ = io.WriteString(w, "proxied")
	}))
	t.Cleanup(proxy.Close)
	tests := []struct {
		name     string
		env      map[string]string
		proxy    config.Proxy
		target   string
		wantVia  bool
		wantAuth string
	}{
		{name: "no proxy at all"},
		{name: "the environment's proxy when none is configured", env: map[string]string{"HTTP_PROXY": proxy.URL}, wantVia: true},
		{name: "the environment's no_proxy", env: map[string]string{"HTTP_PROXY": proxy.URL, "NO_PROXY": "sauron.invalid"}},
		{
			name:    "the configured proxy replaces the environment's",
			env:     map[string]string{"HTTP_PROXY": "http://env-proxy.invalid", "NO_PROXY": "sauron.invalid"},
			proxy:   config.Proxy{URL: proxy.URL},
			wantVia: true,
		},
		{
			name:     "the configured proxy's credentials",
			proxy:    config.Proxy{URL: proxy.URL, Username: "me", Password: "pw"},
			wantVia:  true,
			wantAuth: "Basic " + base64.StdEncoding.EncodeToString([]byte("me:pw")),
		},
		{name: "the configured no_proxy bypasses it", proxy: config.Proxy{URL: proxy.URL, NoProxy: []string{"other.invalid", ".invalid"}}},
		{name: "an https target goes through the configured proxy", proxy: config.Proxy{URL: proxy.URL}, target: "https://sauron.invalid/file", wantVia: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for _, key := range proxyEnv {
				t.Setenv(key, tt.env[key])
			}
			mu.Lock()
			seen = nil
			mu.Unlock()
			url := target
			if tt.target != "" {
				url = tt.target
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
			require.NoError(t, err)

			// Act
			transport, err := newTransport(config.HTTP{Proxy: tt.proxy}, zap.NewNop())
			require.NoError(t, err)
			via, err := transport.Proxy(req)

			// Assert
			require.NoError(t, err)
			if !tt.wantVia {
				assert.Nil(t, via)
				return
			}
			require.NotNil(t, via)
			assert.Equal(t, proxy.Listener.Addr().String(), via.Host)
			if req.URL.Scheme != "http" {
				return
			}
			require.NoError(t, get(t, transport, url))
			mu.Lock()
			defer mu.Unlock()
			require.Len(t, seen, 1)
			assert.Equal(t, target, seen[0].RequestURI, "the proxy receives the absolute URL")
			assert.Equal(t, tt.wantAuth, seen[0].Header.Get("Proxy-Authorization"))
		})
	}
}

// get requests url through transport and fails unless the response is a 200.
func get(t *testing.T, transport http.RoundTripper, url string) error {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)
	res, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	assert.Equal(t, http.StatusOK, res.StatusCode)
	return nil
}
