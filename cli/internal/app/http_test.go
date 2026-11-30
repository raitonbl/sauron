package app

import (
	"encoding/base64"
	"encoding/pem"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestNewHTTPClient(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent.pem")
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(server.Close)
	tests := []struct {
		name    string
		cfg     config.Configuration
		wantErr error
		wantMsg string
	}{
		{name: "every request is traced and logged"},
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
			recorder := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			core, logs := observer.New(zapcore.DebugLevel)

			// Act
			c, err := newHTTPClient(fxtest.NewLifecycle(t), tt.cfg, zap.New(core), tp)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.IsType(t, &otelhttp.Transport{}, c.Transport)
			assert.Zero(t, c.Timeout, "the request's ctx bounds it")
			require.NoError(t, get(t, c.Transport, server.URL))
			require.Len(t, recorder.Ended(), 1)
			entries := logs.FilterMessage("http request").All()
			require.Len(t, entries, 1)
			assert.Equal(t, recorder.Ended()[0].SpanContext().TraceID().String(), entries[0].ContextMap()["trace.id"])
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
			assert.NotSame(t, http.DefaultTransport, transport, "a clone, never the shared default")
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

func TestNewHTTPClientClosesIdleConnectionsOnStop(t *testing.T) {
	// Arrange
	closed := make(chan struct{})
	var once sync.Once
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			once.Do(func() { close(closed) })
		}
	}
	server.Start()
	t.Cleanup(server.Close)
	lc := fxtest.NewLifecycle(t)
	c, err := newHTTPClient(lc, config.Configuration{}, zap.NewNop(), sdktrace.NewTracerProvider())
	require.NoError(t, err)
	resp, err := c.Get(server.URL)
	require.NoError(t, err)
	_, _ = io.Copy(io.Discard, resp.Body)
	require.NoError(t, resp.Body.Close())

	// Act
	lc.RequireStart()
	lc.RequireStop()

	// Assert
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the idle connection stayed open after the stop")
	}
}
