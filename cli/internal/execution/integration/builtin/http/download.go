// Package http downloads the files of the built-in steps with the graph's one client.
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
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpguts"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

const maxRedirects = 10

var (
	errStalledConnect   = errors.New("no connection within http.download.connect_timeout")
	errStalledRead      = errors.New("nothing read within http.download.read_timeout")
	errRedirectRefused  = errors.New("redirect")
	errCredentialsInURL = errors.New("http: the URL holds credentials: set them in http.servers")
)

var credentialHeaders = []string{"Authorization", "Proxy-Authorization", "Cookie"}

type Downloader struct {
	client *http.Client
	// Sorted by the length of their prefix, the longest first.
	servers         []server
	connectTimeout  time.Duration
	readTimeout     time.Duration
	mavenRepository string
	// Why the settings file's mirror is unusable: it fails the Maven steps, not the start.
	mavenRepositoryErr error
}

// Reads the netrc and the Maven settings files once, and only when a server's security or the Maven
// Central mirror needs them. An unusable settings file is reported by MavenRepository.
func New(cfg config.HTTP, token, mavenServer string, client *http.Client, netrc, mavenSettingsPath string) (*Downloader, error) {
	d := &Downloader{
		client:         client,
		connectTimeout: cfg.Download.ConnectTimeout,
		readTimeout:    cfg.Download.ReadTimeout,
	}
	files := newHostFiles(netrc, mavenSettingsPath)
	for _, name := range slices.Sorted(maps.Keys(cfg.Servers)) {
		s, err := newServer(name, cfg.Servers[name], token, files)
		if err != nil {
			return nil, fmt.Errorf("http: server %q: %w", name, err)
		}
		d.servers = append(d.servers, s)
	}
	if mavenServer != "" {
		d.mavenRepository = cfg.Servers[mavenServer].URL
	} else if err := d.useMirror(files); err != nil {
		d.mavenRepositoryErr = fmt.Errorf("http: %w", err)
	}
	slices.SortStableFunc(d.servers, func(a, b server) int { return cmp.Compare(len(b.pathPrefix), len(a.pathPrefix)) })
	return d, nil
}

// The server of registries.maven, else the settings file's mirror of Maven Central, else "". Fails
// when the settings file, which a host may keep for Maven alone, cannot be used.
func (d *Downloader) MavenRepository() (string, error) {
	return d.mavenRepository, d.mavenRepositoryErr
}

// Also adds the credentials of the mirror's <server>, when its id has one.
func (d *Downloader) useMirror(files *hostFiles) error {
	f, err := files.mavenSettings.get()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := f.mirror()
	if errors.Is(err, errNoMirror) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("maven settings file %q: %w", f.path, err)
	}
	if _, err := d.parseURL(m.url); err != nil {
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
		s.authValue = basic(c.login, c.password)
		d.servers = append(d.servers, s)
	}
	d.mavenRepository = m.url
	return nil
}

// One attempt, no retry.
func (d *Downloader) Download(ctx context.Context, rawURL string, headers []service.Header, w io.Writer) error {
	return d.DownloadAuthorized(ctx, rawURL, "", headers, w)
}

// Does what Download does, with the Authorization a tool read from the host's own files, such as
// ~/.npmrc: never a step's. A server of http.servers that matches wins.
func (d *Downloader) DownloadAuthorized(ctx context.Context, rawURL, authorization string, headers []service.Header, w io.Writer) error {
	u, err := d.parseURL(rawURL)
	if err != nil {
		return err
	}
	if !httpguts.ValidHeaderFieldValue(authorization) {
		return errors.New("http: the registry's credential is not a valid header value")
	}
	srv := d.serverFor(u)
	if err := d.checkHeaders(headers, srv); err != nil {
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
		return fmt.Errorf("%s: %w", what, workspace.Redact(err))
	}
	for _, h := range headers {
		req.Header.Add(h.Name, h.Value)
	}
	switch {
	case srv != nil:
		req.Header.Set(srv.authHeader, srv.authValue)
	case authorization != "":
		req.Header.Set("Authorization", authorization)
	}

	res, err := d.clientFor(srv).Do(req)
	if err != nil {
		return d.classifyFailure(ctx, attempt, what, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return workspace.ClassifyStatus(res.StatusCode, fmt.Errorf("%s: %s", what, res.Status))
	}
	body := &watchdogReader{r: res.Body, afterRead: func() { wd.arm(d.readTimeout, errStalledRead) }}
	body.afterRead()
	if _, err := io.Copy(w, body); err != nil {
		if body.firstErr != nil {
			return d.classifyFailure(ctx, attempt, what, err)
		}
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func (d *Downloader) parseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err == nil && u.User != nil {
		return nil, errCredentialsInURL
	}
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("http: %q: not an absolute http or https URL", workspace.RedactURL(raw))
	}
	return u, nil
}

func (d *Downloader) serverFor(u *url.URL) *server {
	for i := range d.servers {
		if d.servers[i].matches(u) {
			return &d.servers[i]
		}
	}
	return nil
}

func (d *Downloader) checkHeaders(headers []service.Header, srv *server) error {
	for _, h := range headers {
		name := textproto.CanonicalMIMEHeaderKey(h.Name)
		switch {
		case !httpguts.ValidHeaderFieldName(h.Name):
			return fmt.Errorf("http: header %q: not a valid name", h.Name)
		case !httpguts.ValidHeaderFieldValue(h.Value):
			return fmt.Errorf("http: header %q: not a valid value", name)
		case slices.Contains(credentialHeaders, name):
			return fmt.Errorf("http: header %q: credentials go in http.servers, never in a step", name)
		case srv != nil && name == srv.authHeader:
			return fmt.Errorf("http: header %q: set by server %q", name, srv.name)
		}
	}
	return nil
}

// Shares the graph's client, transport included. Go drops Authorization on a redirect to another
// domain, but not a custom header, so the redirect policy drops the server's credential wherever
// the server does not match.
func (d *Downloader) clientFor(srv *server) *http.Client {
	c := *d.client
	next := d.client.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if srv != nil && !srv.matches(req.URL) {
			req.Header.Del(srv.authHeader)
		}
		if next == nil {
			if len(via) >= maxRedirects {
				return fmt.Errorf("%w: stopped after %d redirects", errRedirectRefused, maxRedirects)
			}
			return nil
		}
		if err := next(req, via); err != nil {
			if errors.Is(err, http.ErrUseLastResponse) {
				return err
			}
			return fmt.Errorf("%w: %w", errRedirectRefused, err)
		}
		return nil
	}
	return &c
}

// Classifies a failed request or body read: the scenario's ctx ends the step, a stall or a
// transport error may pass on another attempt, a refused redirect will not.
func (d *Downloader) classifyFailure(ctx, attempt context.Context, what string, err error) error {
	err = workspace.Redact(err)
	if ctx.Err() != nil {
		return fmt.Errorf("%s: %w", what, ctx.Err())
	}
	if cause := context.Cause(attempt); errors.Is(cause, errStalledConnect) || errors.Is(cause, errStalledRead) {
		return workspace.Retryable(fmt.Errorf("%s: %w", what, cause))
	}
	if errors.Is(err, errRedirectRefused) {
		return fmt.Errorf("%s: %w", what, err)
	}
	return workspace.Retryable(fmt.Errorf("%s: %w", what, err))
}

type server struct {
	name                     string
	scheme, host, pathPrefix string
	hostname                 string
	authHeader, authValue    string
}

func newServer(name string, cfg config.Server, repoToken string, files *hostFiles) (server, error) {
	s, err := serverAt(name, cfg.URL)
	if err != nil {
		return server{}, err
	}
	sec := cfg.Security
	switch sec.Type {
	case config.SecurityBasic:
		s.authValue = basic(sec.Username, sec.Password)
	case config.SecurityBearer:
		s.authValue = "Bearer " + sec.Token
	case config.SecurityHeader:
		s.authHeader, s.authValue = textproto.CanonicalMIMEHeaderKey(sec.Header), sec.Value
	case config.SecurityRepository:
		s.authValue = "Bearer " + repoToken
	case config.SecurityNetrc:
		f, err := files.netrc.get()
		if err != nil {
			return server{}, err
		}
		c, err := f.credential(s.hostname)
		if err != nil {
			return server{}, err
		}
		s.authValue = basic(c.login, c.password)
	case config.SecurityMaven:
		f, err := files.mavenSettings.get()
		if err != nil {
			return server{}, err
		}
		c, err := f.credential(sec.Server)
		if err != nil {
			return server{}, err
		}
		s.authValue = basic(c.login, c.password)
	default:
		return server{}, fmt.Errorf("security type %q is unknown", sec.Type)
	}
	return s, nil
}

// The path prefix matches on a / boundary only.
func (s *server) matches(u *url.URL) bool {
	if u.Scheme != s.scheme || !strings.EqualFold(u.Host, s.host) {
		return false
	}
	return u.Path == s.pathPrefix || strings.HasPrefix(u.Path, s.pathPrefix+"/")
}

// Cancels an attempt, with the stall as the cause, when its armed timer fires.
type watchdog struct {
	mu     sync.Mutex
	timer  *time.Timer
	cancel context.CancelCauseFunc
}

// Replaces the running timer; a d of 0 or less is no limit.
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

type watchdogReader struct {
	r         io.Reader
	afterRead func()
	firstErr  error
}

func (r *watchdogReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.afterRead()
	if err != nil && !errors.Is(err, io.EOF) && r.firstErr == nil {
		r.firstErr = err
	}
	return n, err //nolint:wrapcheck // io.Copy compares io.EOF as is
}

func serverAt(name, rawURL string) (server, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return server{}, errors.New("url: not an absolute URL")
	}
	return server{name: name, scheme: u.Scheme, host: u.Host, hostname: u.Hostname(), pathPrefix: strings.TrimSuffix(u.Path, "/"), authHeader: "Authorization"}, nil
}

func basic(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}
