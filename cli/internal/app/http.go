package app

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/afero"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"golang.org/x/net/http/httpproxy"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// newHTTPClient is the client every outbound call is made with: the base transport of
// http.tls and http.proxy, then each member of the graph's "http.client" group, which
// wraps it. It has no timeout of its own: each request's ctx bounds it.
func newHTTPClient(in struct {
	fx.In
	Config  config.Configuration
	Fs      afero.Fs
	Logger  *zap.Logger
	Options []func(*http.Client) `group:"http.client"`
}) (*http.Client, error) {
	transport, err := newTransport(in.Config.HTTP, in.Fs, in.Logger)
	if err != nil {
		return nil, err
	}
	c := &http.Client{Transport: transport}
	for _, configure := range in.Options {
		configure(c)
	}
	return c, nil
}

// newTransport clones http.DefaultTransport, so the shared default is never changed.
func newTransport(cfg config.HTTP, fs afero.Fs, logger *zap.Logger) (*http.Transport, error) {
	t := http.DefaultTransport.(*http.Transport).Clone()
	tlsConfig, err := newTLSConfig(cfg.TLS, fs)
	if err != nil {
		return nil, err
	}
	if cfg.TLS.InsecureSkipVerify {
		logger.Warn("http.tls.insecure_skip_verify is set: no server certificate is verified")
	}
	t.TLSClientConfig = tlsConfig
	if t.Proxy, err = newProxy(cfg.Proxy); err != nil {
		return nil, err
	}
	return t, nil
}

// newTLSConfig trusts ca_file besides the system's roots, never instead of them.
func newTLSConfig(c config.TLS, fs afero.Fs) (*tls.Config, error) {
	tc := &tls.Config{InsecureSkipVerify: c.InsecureSkipVerify} //nolint:gosec // asked for, and warned about at startup
	if c.CAFile == "" {
		return tc, nil
	}
	data, err := afero.ReadFile(fs, c.CAFile)
	if err != nil {
		return nil, fmt.Errorf("http: tls.ca_file: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(data) {
		return nil, fmt.Errorf("http: tls.ca_file %q: holds no PEM certificate", c.CAFile)
	}
	tc.RootCAs = pool
	return tc, nil
}

// newProxy reads the environment's proxy when the configuration names none; one it names
// replaces the environment's entirely, no_proxy included. The environment is read here,
// not once per process as http.ProxyFromEnvironment does.
func newProxy(p config.Proxy) (func(*http.Request) (*url.URL, error), error) {
	pc := httpproxy.FromEnvironment()
	if p.URL != "" {
		u, err := url.Parse(p.URL)
		if err != nil {
			return nil, fmt.Errorf("http: proxy.url: %w", err)
		}
		if p.Username != "" {
			u.User = url.UserPassword(p.Username, p.Password)
		}
		pc = &httpproxy.Config{HTTPProxy: u.String(), HTTPSProxy: u.String(), NoProxy: strings.Join(p.NoProxy, ",")}
	}
	proxy := pc.ProxyFunc()
	return func(r *http.Request) (*url.URL, error) { return proxy(r.URL) }, nil
}
