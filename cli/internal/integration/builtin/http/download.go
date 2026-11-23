// Package http downloads the files of the built-in steps with the graph's one client:
// the credentials of the server each URL matches, the step's headers, and the stall
// timeouts of one attempt.
package http

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spf13/afero"
	"golang.org/x/net/http/httpguts"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

// maxRedirects is the limit of the client's default redirect policy.
const maxRedirects = 10

var (
	errStalledConnect   = errors.New("no connection within http.download.connect_timeout")
	errStalledRead      = errors.New("nothing read within http.download.read_timeout")
	errRedirect         = errors.New("redirect")
	errCredentialsInURL = errors.New("http: the URL holds credentials: set them in http.servers")
)

// refused are the step headers that carry credentials, which only a server's security sets.
var refused = []string{"Authorization", "Proxy-Authorization", "Cookie"}

type Downloader struct {
	client *http.Client
	// servers are sorted by the length of their prefix, the longest first.
	servers         []server
	connectTimeout  time.Duration
	readTimeout     time.Duration
	mavenRepository string
}

// New reads the netrc file and the Maven settings file through fs once, when a server's
// security is netrc or maven, and the settings file for the mirror of Maven Central when
// registries.maven names no server.
func New(cfg config.Configuration, client *http.Client, fs afero.Fs) (*Downloader, error) {
	d := &Downloader{
		client:         client,
		connectTimeout: cfg.HTTP.Download.ConnectTimeout,
		readTimeout:    cfg.HTTP.Download.ReadTimeout,
	}
	files := &hostFiles{fs: fs}
	for _, name := range slices.Sorted(maps.Keys(cfg.HTTP.Servers)) {
		s, err := newServer(name, cfg.HTTP.Servers[name], cfg.Repository.Token, files)
		if err != nil {
			return nil, fmt.Errorf("http: server %q: %w", name, err)
		}
		d.servers = append(d.servers, s)
	}
	if name := cfg.Registries.Maven.Server; name != "" {
		d.mavenRepository = cfg.HTTP.Servers[name].URL
	} else if err := d.useMirror(files); err != nil {
		return nil, err
	}
	slices.SortStableFunc(d.servers, func(a, b server) int { return cmp.Compare(len(b.prefix), len(a.prefix)) })
	return d, nil
}

// MavenRepository is the URL of the Maven repository the host uses: the server of
// registries.maven, else the mirror of Maven Central in the settings file, else "".
func (d *Downloader) MavenRepository() string { return d.mavenRepository }

// useMirror makes the settings file's mirror of Maven Central the Maven repository, with
// the credentials of the <server> of its id when there is one. No settings file is no mirror.
func (d *Downloader) useMirror(files *hostFiles) error {
	f, err := files.settingsFile()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	m, ok, err := f.mirror()
	if err != nil {
		return fmt.Errorf("maven settings file %q: %w", f.path, err)
	}
	if !ok {
		return nil
	}
	if _, err := parseURL(m.url); err != nil {
		return fmt.Errorf("maven settings file %q: <mirror> %q: %w", f.path, m.id, err)
	}
	s, err := serverAt("mirror "+m.id, m.url)
	if err != nil {
		return err
	}
	c, err := f.credential(m.id)
	switch {
	case errors.Is(err, errNoServer):
	case err != nil:
		return err
	default:
		s.value = basic(c.login, c.password)
		d.servers = append(d.servers, s)
	}
	d.mavenRepository = m.url
	return nil
}

// Download makes one attempt: a GET of url, with headers, streamed to w.
func (d *Downloader) Download(ctx context.Context, rawURL string, headers []service.Header, w io.Writer) error {
	return d.DownloadAuthorized(ctx, rawURL, "", headers, w)
}

// DownloadAuthorized is Download with the Authorization a tool read from the host's own
// files, such as ~/.npmrc: never a step's. A server of http.servers that matches wins.
func (d *Downloader) DownloadAuthorized(ctx context.Context, rawURL, authorization string, headers []service.Header, w io.Writer) error {
	u, err := parseURL(rawURL)
	if err != nil {
		return err
	}
	if !httpguts.ValidHeaderFieldValue(authorization) {
		return errors.New("http: the registry's credential is not a valid header value")
	}
	srv := d.match(u)
	if err := checkHeaders(headers, srv); err != nil {
		return err
	}
	what := "http: GET " + workspace.RedactURL(u.String())
	if srv != nil {
		what += fmt.Sprintf(" (server %q)", srv.name)
	}

	attempt, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	wd := &watchdog{cancel: cancel}
	defer wd.stop()
	attempt = httptrace.WithClientTrace(attempt, &httptrace.ClientTrace{
		GetConn: func(string) { wd.arm(d.connectTimeout, errStalledConnect) },
		// Waiting for the response is idle time too, bounded like a body read.
		GotConn: func(httptrace.GotConnInfo) { wd.arm(d.readTimeout, errStalledRead) },
	})
	req, err := http.NewRequestWithContext(attempt, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	for _, h := range headers {
		req.Header.Add(h.Name, h.Value)
	}
	switch {
	case srv != nil:
		req.Header.Set(srv.header, srv.value)
	case authorization != "":
		req.Header.Set("Authorization", authorization)
	}

	res, err := d.clientFor(srv).Do(req)
	if err != nil {
		return failed(ctx, attempt, what, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		err := fmt.Errorf("%s: %s", what, res.Status)
		switch {
		case workspace.RetryableStatus(res.StatusCode):
			return workspace.Retryable(err)
		case res.StatusCode == http.StatusNotFound:
			return fmt.Errorf("%w: %w", err, service.ErrNotFound)
		}
		return err
	}
	body := &idleReader{r: res.Body, read: func() { wd.arm(d.readTimeout, errStalledRead) }}
	body.read()
	if _, err := io.Copy(w, body); err != nil {
		if body.err != nil {
			return failed(ctx, attempt, what, err)
		}
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func parseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err == nil && u.User != nil {
		return nil, errCredentialsInURL
	}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("http: %q: not an absolute http or https URL", raw)
	}
	return u, nil
}

func (d *Downloader) match(u *url.URL) *server {
	for i := range d.servers {
		if d.servers[i].matches(u) {
			return &d.servers[i]
		}
	}
	return nil
}

func checkHeaders(headers []service.Header, srv *server) error {
	for _, h := range headers {
		name := textproto.CanonicalMIMEHeaderKey(h.Name)
		switch {
		case !httpguts.ValidHeaderFieldName(h.Name):
			return fmt.Errorf("http: header %q: not a valid name", h.Name)
		case !httpguts.ValidHeaderFieldValue(h.Value):
			return fmt.Errorf("http: header %q: not a valid value", name)
		case slices.Contains(refused, name):
			return fmt.Errorf("http: header %q: credentials go in http.servers, never in a step", name)
		case srv != nil && name == srv.header:
			return fmt.Errorf("http: header %q: set by server %q", name, srv.name)
		}
	}
	return nil
}

// clientFor shares the graph's client, transport included. Go drops Authorization on a
// redirect to another domain, but not a custom header, so the redirect policy drops the
// server's credential wherever the server does not match.
func (d *Downloader) clientFor(srv *server) *http.Client {
	c := *d.client
	next := d.client.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if srv != nil && !srv.matches(req.URL) {
			req.Header.Del(srv.header)
		}
		if next == nil {
			if len(via) >= maxRedirects {
				return fmt.Errorf("%w: stopped after %d redirects", errRedirect, maxRedirects)
			}
			return nil
		}
		if err := next(req, via); err != nil {
			if errors.Is(err, http.ErrUseLastResponse) {
				return err //nolint:wrapcheck // the client compares it as is
			}
			return fmt.Errorf("%w: %w", errRedirect, err)
		}
		return nil
	}
	return &c
}

// failed classifies a failed request or body read: the scenario's ctx ends the step, a
// stall or a transport error may pass on another attempt, a refused redirect will not.
func failed(ctx, attempt context.Context, what string, err error) error {
	err = workspace.Redact(err)
	if ctx.Err() != nil {
		return fmt.Errorf("%s: %w", what, ctx.Err())
	}
	if cause := context.Cause(attempt); errors.Is(cause, errStalledConnect) || errors.Is(cause, errStalledRead) {
		return workspace.Retryable(fmt.Errorf("%s: %w", what, cause))
	}
	if errors.Is(err, errRedirect) {
		return fmt.Errorf("%s: %w", what, err)
	}
	return workspace.Retryable(fmt.Errorf("%s: %w", what, err))
}

// server is the security of the requests under a URL: one header, set on the request.
type server struct {
	name                 string
	scheme, host, prefix string
	hostname             string
	header, value        string
}

func newServer(name string, cfg config.Server, repoToken string, files *hostFiles) (server, error) {
	s, err := serverAt(name, cfg.URL)
	if err != nil {
		return server{}, err
	}
	sec := cfg.Security
	switch sec.Type {
	case config.SecurityBasic:
		s.value = basic(sec.Username, sec.Password)
	case config.SecurityBearer:
		s.value = "Bearer " + sec.Token
	case config.SecurityHeader:
		s.header, s.value = textproto.CanonicalMIMEHeaderKey(sec.Header), sec.Value
	case config.SecurityRepository:
		s.value = "Bearer " + repoToken
	case config.SecurityNetrc:
		f, err := files.netrcFile()
		if err != nil {
			return server{}, err
		}
		c, err := f.credential(s.hostname)
		if err != nil {
			return server{}, err
		}
		s.value = basic(c.login, c.password)
	case config.SecurityMaven:
		f, err := files.settingsFile()
		if err != nil {
			return server{}, err
		}
		c, err := f.credential(sec.Server)
		if err != nil {
			return server{}, err
		}
		s.value = basic(c.login, c.password)
	default:
		return server{}, fmt.Errorf("security type %q is unknown", sec.Type)
	}
	return s, nil
}

// serverAt is the server at rawURL, with no credential yet.
func serverAt(name, rawURL string) (server, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return server{}, errors.New("url: not an absolute URL")
	}
	return server{name: name, scheme: u.Scheme, host: u.Host, hostname: u.Hostname(), prefix: strings.TrimSuffix(u.Path, "/"), header: "Authorization"}, nil
}

// matches compares the scheme and the host, and the path on a / boundary.
func (s *server) matches(u *url.URL) bool {
	if u.Scheme != s.scheme || !strings.EqualFold(u.Host, s.host) {
		return false
	}
	return u.Path == s.prefix || strings.HasPrefix(u.Path, s.prefix+"/")
}

func basic(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}

// hostFiles reads the host's credential files, each once and only when asked.
type hostFiles struct {
	fs       afero.Fs
	netrc    *netrcFile
	settings *settingsFile
}

func (h *hostFiles) netrcFile() (*netrcFile, error) {
	if h.netrc == nil {
		f, err := readNetrc(h.fs)
		if err != nil {
			return nil, err
		}
		h.netrc = f
	}
	return h.netrc, nil
}

func (h *hostFiles) settingsFile() (*settingsFile, error) {
	if h.settings == nil {
		f, err := readSettings(h.fs)
		if err != nil {
			return nil, err
		}
		h.settings = f
	}
	return h.settings, nil
}

// netrcFile is the netrc file, $NETRC or else ~/.netrc, and its credentials.
type netrcFile struct {
	path string
	netrc
}

func readNetrc(fs afero.Fs) (*netrcFile, error) {
	p := os.Getenv("NETRC")
	if p == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("netrc file: %w", err)
		}
		p = filepath.Join(home, ".netrc")
	}
	data, err := afero.ReadFile(fs, p)
	if err != nil {
		return nil, fmt.Errorf("netrc file %q: %w", p, err)
	}
	n, err := parseNetrc(string(data))
	if err != nil {
		return nil, fmt.Errorf("netrc file %q: %w", p, err)
	}
	return &netrcFile{path: p, netrc: n}, nil
}

func (f *netrcFile) credential(host string) (credential, error) {
	c, ok := f.lookup(host)
	if !ok {
		return credential{}, fmt.Errorf("netrc file %q has no machine %q", f.path, host)
	}
	if c.login == "" {
		return credential{}, fmt.Errorf("netrc file %q: machine %q has no login", f.path, host)
	}
	return c, nil
}

// watchdog cancels an attempt, with the stall as the cause, when its armed timer fires.
type watchdog struct {
	mu     sync.Mutex
	timer  *time.Timer
	cancel context.CancelCauseFunc
}

// arm replaces the running timer; a d of 0 or less is no limit.
func (w *watchdog) arm(d time.Duration, cause error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
	if d > 0 {
		w.timer = time.AfterFunc(d, func() { w.cancel(cause) })
	}
}

func (w *watchdog) stop() { w.arm(0, nil) }

// idleReader calls read after every read of the body, and keeps its first failure.
type idleReader struct {
	r    io.Reader
	read func()
	err  error
}

func (r *idleReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.read()
	if err != nil && !errors.Is(err, io.EOF) && r.err == nil {
		r.err = err
	}
	return n, err //nolint:wrapcheck // io.Copy compares io.EOF as is
}
