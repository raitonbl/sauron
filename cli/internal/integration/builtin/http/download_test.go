package http

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

const (
	netrcPath = "/etc/sauron/netrc"
	netrcData = "machine 127.0.0.1 login ann password one\n"

	settingsPath = "/etc/sauron/settings.xml"
	repoToken    = "repo-token"
	secretWord   = "s3cr3t"
)

var errDisk = errors.New("disk full")

func newConfig(opts ...func(*config.Configuration)) config.Configuration {
	var cfg config.Configuration
	cfg.Repository.Token = repoToken
	cfg.HTTP.Download.ConnectTimeout = 5 * time.Second
	cfg.HTTP.Download.ReadTimeout = 5 * time.Second
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}

func withServer(name, url string, sec config.Security) func(*config.Configuration) {
	return func(cfg *config.Configuration) {
		if cfg.HTTP.Servers == nil {
			cfg.HTTP.Servers = map[string]config.Server{}
		}
		cfg.HTTP.Servers[name] = config.Server{URL: url, Security: sec}
	}
}

func withTimeouts(connect, read time.Duration) func(*config.Configuration) {
	return func(cfg *config.Configuration) {
		cfg.HTTP.Download.ConnectTimeout = connect
		cfg.HTTP.Download.ReadTimeout = read
	}
}

func basicAuth(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

// recorder is a server that records the headers of the last request it served.
type recorder struct {
	mu     sync.Mutex
	header http.Header
	hits   atomic.Int32
}

func (r *recorder) record(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.header = req.Header.Clone()
	r.hits.Add(1)
}

func (r *recorder) last() http.Header {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.header
}

func newRecorder(t *testing.T, handler http.HandlerFunc) (*recorder, *httptest.Server) {
	t.Helper()
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		rec.record(req)
		handler(w, req)
	}))
	t.Cleanup(srv.Close)
	return rec, srv
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errDisk }

// requireDownloadError checks err against want, a part of its message ("" for no error),
// and that it names no secret.
func requireDownloadError(t *testing.T, err error, want string, retryable bool) {
	t.Helper()
	if want == "" {
		require.NoError(t, err)
		return
	}
	require.ErrorContains(t, err, want)
	assert.NotContains(t, err.Error(), secretWord)
	assert.Equal(t, retryable, errors.Is(err, workspace.ErrRetryable))
}

func TestNew(t *testing.T) {
	const host = "https://nexus.local/releases"
	tests := []struct {
		name      string
		env       map[string]string
		files     map[string]string
		security  config.Security
		wantValue string
		wantErr   string
	}{
		{
			name:      "reads the netrc file NETRC names",
			env:       map[string]string{"NETRC": netrcPath},
			files:     map[string]string{netrcPath: "machine nexus.local login ann password one\n"},
			security:  config.Security{Type: config.SecurityNetrc},
			wantValue: basicAuth("ann", "one"),
		},
		{
			name:      "reads ~/.netrc without NETRC",
			env:       map[string]string{"NETRC": "", "HOME": "/home/ann"},
			files:     map[string]string{"/home/ann/.netrc": "machine nexus.local login ann password two\n"},
			security:  config.Security{Type: config.SecurityNetrc},
			wantValue: basicAuth("ann", "two"),
		},
		{
			name:     "a missing netrc file",
			env:      map[string]string{"NETRC": netrcPath},
			security: config.Security{Type: config.SecurityNetrc},
			wantErr:  `http: server "nexus": netrc file "/etc/sauron/netrc"`,
		},
		{
			name:     "no machine for the server's host",
			env:      map[string]string{"NETRC": netrcPath},
			files:    map[string]string{netrcPath: "machine other.local login ann password one\n"},
			security: config.Security{Type: config.SecurityNetrc},
			wantErr:  `http: server "nexus": netrc file "/etc/sauron/netrc" has no machine "nexus.local"`,
		},
		{
			name:     "a machine without a login",
			env:      map[string]string{"NETRC": netrcPath},
			files:    map[string]string{netrcPath: "machine nexus.local password one\n"},
			security: config.Security{Type: config.SecurityNetrc},
			wantErr:  `http: server "nexus": netrc file "/etc/sauron/netrc": machine "nexus.local" has no login`,
		},
		{
			name:      "reads the settings file MAVEN_SETTINGS names",
			env:       map[string]string{"MAVEN_SETTINGS": settingsPath},
			files:     map[string]string{settingsPath: serverSettings("nexus-releases", "ann", "one")},
			security:  config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantValue: basicAuth("ann", "one"),
		},
		{
			name:      "reads ~/.m2/settings.xml without MAVEN_SETTINGS",
			env:       map[string]string{"MAVEN_SETTINGS": "", "HOME": "/home/ann"},
			files:     map[string]string{"/home/ann/.m2/settings.xml": serverSettings("nexus-releases", "ann", "two")},
			security:  config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantValue: basicAuth("ann", "two"),
		},
		{
			name:     "a missing settings file",
			env:      map[string]string{"MAVEN_SETTINGS": settingsPath},
			security: config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantErr:  `http: server "nexus": maven settings file "/etc/sauron/settings.xml"`,
		},
		{
			name:     "no <server> with the id",
			env:      map[string]string{"MAVEN_SETTINGS": settingsPath},
			files:    map[string]string{settingsPath: serverSettings("other", "ann", "one")},
			security: config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantErr:  `http: server "nexus": maven settings file "/etc/sauron/settings.xml": no <server> "nexus-releases"`,
		},
		{
			name:     "an encrypted password",
			env:      map[string]string{"MAVEN_SETTINGS": settingsPath},
			files:    map[string]string{settingsPath: serverSettings("nexus-releases", "ann", "{one}")},
			security: config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantErr:  "encrypted password",
		},
		{
			name:      "reads no netrc file when no server needs it",
			env:       map[string]string{"NETRC": netrcPath},
			security:  config.Security{Type: config.SecurityBearer, Token: secretWord},
			wantValue: "Bearer " + secretWord,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			fs := afero.NewMemMapFs()
			for p, data := range tt.files {
				require.NoError(t, afero.WriteFile(fs, p, []byte(data), 0o600))
			}
			cfg := newConfig(withServer("nexus", host, tt.security))

			// Act
			d, err := New(cfg, http.DefaultClient, fs)

			// Assert
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.NotContains(t, err.Error(), "one")
				return
			}
			require.NoError(t, err)
			require.Len(t, d.servers, 1)
			assert.Equal(t, tt.wantValue, d.servers[0].value)
		})
	}
}

func serverSettings(id, username, password string) string {
	return "<settings><servers><server><id>" + id + "</id><username>" + username + "</username><password>" + password + "</password></server></servers></settings>"
}

func TestMavenRepository(t *testing.T) {
	const mirrorXML = `<settings><mirrors><mirror><id>nexus-mirror</id><mirrorOf>*</mirrorOf><url>https://mirror.local/maven</url></mirror></mirrors>` +
		`<servers><server><id>nexus-mirror</id><username>ann</username><password>one</password></server></servers></settings>`
	tests := []struct {
		name        string
		settings    string
		configure   func(*config.Configuration)
		want        string
		wantServers int
		wantValue   string
		wantErr     string
	}{
		{name: "Maven Central without a server or a settings file"},
		{
			name: "the server of registries.maven",
			configure: func(cfg *config.Configuration) {
				withServer("nexus", "https://nexus.local/maven", config.Security{Type: config.SecurityBearer, Token: "t"})(cfg)
				cfg.Registries.Maven.Server = "nexus"
			},
			want: "https://nexus.local/maven", wantServers: 1, wantValue: "Bearer t",
		},
		{
			name:        "the mirror of Maven Central, with the credentials of its server",
			settings:    mirrorXML,
			want:        "https://mirror.local/maven",
			wantServers: 1, wantValue: basicAuth("ann", "one"),
		},
		{
			name:     "a mirror without a server of the same id is anonymous",
			settings: `<settings><mirrors><mirror><id>m</id><mirrorOf>central</mirrorOf><url>https://mirror.local/maven</url></mirror></mirrors></settings>`,
			want:     "https://mirror.local/maven",
		},
		{
			name:     "another repository's mirror is ignored",
			settings: `<settings><mirrors><mirror><id>m</id><mirrorOf>snapshots</mirrorOf><url>https://mirror.local/maven</url></mirror></mirrors></settings>`,
		},
		{
			name:     "a configured server wins over the mirror",
			settings: mirrorXML,
			configure: func(cfg *config.Configuration) {
				withServer("nexus", "https://nexus.local/maven", config.Security{Type: config.SecurityBearer, Token: "t"})(cfg)
				cfg.Registries.Maven.Server = "nexus"
			},
			want:        "https://nexus.local/maven",
			wantServers: 1, wantValue: "Bearer t",
		},
		{
			name:     "the password of the mirror's server encrypted",
			settings: strings.Replace(mirrorXML, "<password>one</password>", "<password>{one}</password>", 1),
			wantErr:  "encrypted password",
		},
		{name: "a settings file that is not XML", settings: "<settings>", wantErr: "maven settings file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("MAVEN_SETTINGS", settingsPath)
			fs := afero.NewMemMapFs()
			if tt.settings != "" {
				require.NoError(t, afero.WriteFile(fs, settingsPath, []byte(tt.settings), 0o600))
			}
			cfg := newConfig()
			if tt.configure != nil {
				tt.configure(&cfg)
			}

			// Act
			d, err := New(cfg, http.DefaultClient, fs)

			// Assert
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.NotContains(t, err.Error(), "one")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, d.MavenRepository())
			require.Len(t, d.servers, tt.wantServers)
			if tt.wantServers > 0 {
				assert.Equal(t, tt.wantValue, d.servers[0].value)
			}
		})
	}
}

func TestDownloadMirrorCredentials(t *testing.T) {
	// Arrange
	rec, srv := newRecorder(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "jar") })
	t.Setenv("MAVEN_SETTINGS", settingsPath)
	fs := afero.NewMemMapFs()
	data := `<settings><mirrors><mirror><id>m</id><mirrorOf>*</mirrorOf><url>` + srv.URL + `/maven</url></mirror></mirrors>` +
		`<servers><server><id>m</id><username>ann</username><password>one</password></server></servers></settings>`
	require.NoError(t, afero.WriteFile(fs, settingsPath, []byte(data), 0o600))
	d, err := New(newConfig(), srv.Client(), fs)
	require.NoError(t, err)

	// Act
	err = d.Download(t.Context(), d.MavenRepository()+"/org/acme/app/1.0/app-1.0.jar", nil, io.Discard)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, basicAuth("ann", "one"), rec.last().Get("Authorization"))
}

func TestDownload(t *testing.T) {
	tests := []struct {
		name          string
		handler       http.HandlerFunc
		url           func(base string) string
		security      config.Security
		headers       []service.Header
		w             io.Writer
		wantBody      string
		wantHeader    http.Header
		wantErr       string
		wantRetryable bool
		wantNotFound  bool
		wantHits      int32
	}{
		{
			name:     "streams the body",
			handler:  func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") },
			wantBody: "hello",
			wantHits: 1,
		},
		{
			name:       "sends the step's headers",
			handler:    func(http.ResponseWriter, *http.Request) {},
			headers:    []service.Header{{Name: "accept", Value: "application/zip"}, {Name: "X-Trace", Value: "1"}},
			wantHeader: http.Header{"Accept": {"application/zip"}, "X-Trace": {"1"}},
			wantHits:   1,
		},
		{
			name:         "a 404 is not retried and is not found",
			handler:      func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
			wantErr:      "/releases/app.zip: 404 Not Found",
			wantNotFound: true,
			wantHits:     1,
		},
		{
			name:     "a 401 names the server, not retried",
			handler:  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
			security: config.Security{Type: config.SecurityBearer, Token: secretWord},
			wantErr:  `(server "nexus"): 401 Unauthorized`,
			wantHits: 1,
		},
		{
			name:     "a 403 is not retried",
			handler:  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
			wantErr:  "403 Forbidden",
			wantHits: 1,
		},
		{
			name:          "a 503 is retried",
			handler:       func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
			wantErr:       "503 Service Unavailable",
			wantRetryable: true,
			wantHits:      1,
		},
		{
			name:          "a 429 is retried",
			handler:       func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
			wantErr:       "429 Too Many Requests",
			wantRetryable: true,
			wantHits:      1,
		},
		{
			name: "a truncated body is retried",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				conn, buf, err := w.(http.Hijacker).Hijack()
				if err != nil {
					return
				}
				_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\nabc")
				_ = buf.Flush()
				_ = conn.Close()
			},
			wantBody:      "abc",
			wantErr:       "unexpected EOF",
			wantRetryable: true,
			wantHits:      1,
		},
		{
			name:     "a write error is not retried",
			handler:  func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") },
			w:        failingWriter{},
			wantErr:  "disk full",
			wantHits: 1,
		},
		{
			name:    "a refused connection is retried",
			handler: func(http.ResponseWriter, *http.Request) {},
			url: func(string) string {
				closed := httptest.NewServer(http.NotFoundHandler())
				closed.Close()
				return closed.URL + "/app.zip"
			},
			wantErr:       "http: GET ",
			wantRetryable: true,
		},
		{
			name:    "a URL with user info is refused",
			handler: func(http.ResponseWriter, *http.Request) {},
			url: func(base string) string {
				return strings.Replace(base, "http://", "http://ann:"+secretWord+"@", 1) + "/releases/app.zip"
			},
			wantErr: "http: the URL holds credentials: set them in http.servers",
		},
		{
			name:    "a URL that is not http is refused",
			handler: func(http.ResponseWriter, *http.Request) {},
			url:     func(string) string { return "ftp://nexus.local/app.zip" },
			wantErr: `http: "ftp://nexus.local/app.zip": not an absolute http or https URL`,
		},
		{
			name:    "an Authorization header is refused",
			handler: func(http.ResponseWriter, *http.Request) {},
			headers: []service.Header{{Name: "authorization", Value: secretWord}},
			wantErr: `http: header "Authorization": credentials go in http.servers, never in a step`,
		},
		{
			name:    "a Proxy-Authorization header is refused",
			handler: func(http.ResponseWriter, *http.Request) {},
			headers: []service.Header{{Name: "Proxy-Authorization", Value: secretWord}},
			wantErr: `http: header "Proxy-Authorization": credentials go in http.servers, never in a step`,
		},
		{
			name:    "a Cookie header is refused",
			handler: func(http.ResponseWriter, *http.Request) {},
			headers: []service.Header{{Name: "Cookie", Value: secretWord}},
			wantErr: `http: header "Cookie": credentials go in http.servers, never in a step`,
		},
		{
			name:     "the header the server's security sets is refused",
			handler:  func(http.ResponseWriter, *http.Request) {},
			security: config.Security{Type: config.SecurityHeader, Header: "x-api-key", Value: secretWord},
			headers:  []service.Header{{Name: "X-Api-Key", Value: "mine"}},
			wantErr:  `http: header "X-Api-Key": set by server "nexus"`,
		},
		{
			name:    "a header name that is not valid is refused",
			handler: func(http.ResponseWriter, *http.Request) {},
			headers: []service.Header{{Name: "X Trace", Value: "1"}},
			wantErr: `http: header "X Trace": not a valid name`,
		},
		{
			name:    "a header value that is not valid is refused",
			handler: func(http.ResponseWriter, *http.Request) {},
			headers: []service.Header{{Name: "X-Trace", Value: "a\r\nInjected: " + secretWord}},
			wantErr: `http: header "X-Trace": not a valid value`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, srv := newRecorder(t, tt.handler)
			opts := []func(*config.Configuration){}
			if tt.security.Type != "" {
				opts = append(opts, withServer("nexus", srv.URL+"/releases", tt.security))
			}
			d, err := New(newConfig(opts...), srv.Client(), afero.NewMemMapFs())
			require.NoError(t, err)
			url := srv.URL + "/releases/app.zip"
			if tt.url != nil {
				url = tt.url(srv.URL)
			}
			var buf bytes.Buffer
			w := tt.w
			if w == nil {
				w = &buf
			}

			// Act
			err = d.Download(t.Context(), url, tt.headers, w)

			// Assert
			requireDownloadError(t, err, tt.wantErr, tt.wantRetryable)
			assert.Equal(t, tt.wantNotFound, errors.Is(err, service.ErrNotFound))
			assert.Equal(t, tt.wantHits, rec.hits.Load())
			assert.Equal(t, tt.wantBody, buf.String())
			assert.Subset(t, rec.last(), tt.wantHeader)
		})
	}
}

func TestDownloadSecurity(t *testing.T) {
	tests := []struct {
		name       string
		servers    func(base string) map[string]config.Server
		path       string
		wantHeader string
		wantValue  string
	}{
		{
			name: "basic",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base, Security: config.Security{Type: config.SecurityBasic, Username: "ann", Password: secretWord}}}
			},
			path:       "/app.zip",
			wantHeader: "Authorization",
			wantValue:  basicAuth("ann", secretWord),
		},
		{
			name: "bearer",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base, Security: config.Security{Type: config.SecurityBearer, Token: secretWord}}}
			},
			path:       "/app.zip",
			wantHeader: "Authorization",
			wantValue:  "Bearer " + secretWord,
		},
		{
			name: "header",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base, Security: config.Security{Type: config.SecurityHeader, Header: "private-token", Value: secretWord}}}
			},
			path:       "/app.zip",
			wantHeader: "Private-Token",
			wantValue:  secretWord,
		},
		{
			name: "repository",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base, Security: config.Security{Type: config.SecurityRepository}}}
			},
			path:       "/app.zip",
			wantHeader: "Authorization",
			wantValue:  "Bearer " + repoToken,
		},
		{
			name: "netrc",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base, Security: config.Security{Type: config.SecurityNetrc}}}
			},
			path:       "/app.zip",
			wantHeader: "Authorization",
			wantValue:  basicAuth("ann", "one"),
		},
		{
			name: "a path under the prefix matches",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base + "/repo", Security: config.Security{Type: config.SecurityBearer, Token: secretWord}}}
			},
			path:       "/repo/app.zip",
			wantHeader: "Authorization",
			wantValue:  "Bearer " + secretWord,
		},
		{
			name: "the prefix itself matches",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base + "/repo/", Security: config.Security{Type: config.SecurityBearer, Token: secretWord}}}
			},
			path:       "/repo",
			wantHeader: "Authorization",
			wantValue:  "Bearer " + secretWord,
		},
		{
			name: "a prefix ends on a / boundary",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: base + "/repo", Security: config.Security{Type: config.SecurityBearer, Token: secretWord}}}
			},
			path:       "/repository/app.zip",
			wantHeader: "Authorization",
		},
		{
			name: "the longest prefix wins",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{
					"all":  {URL: base, Security: config.Security{Type: config.SecurityBasic, Username: "ann", Password: "one"}},
					"repo": {URL: base + "/repo", Security: config.Security{Type: config.SecurityBearer, Token: secretWord}},
				}
			},
			path:       "/repo/app.zip",
			wantHeader: "Authorization",
			wantValue:  "Bearer " + secretWord,
		},
		{
			name: "another scheme does not match",
			servers: func(base string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: strings.Replace(base, "http://", "https://", 1), Security: config.Security{Type: config.SecurityBearer, Token: secretWord}}}
			},
			path:       "/app.zip",
			wantHeader: "Authorization",
		},
		{
			name: "another host does not match",
			servers: func(string) map[string]config.Server {
				return map[string]config.Server{"nexus": {URL: "http://nexus.local", Security: config.Security{Type: config.SecurityBearer, Token: secretWord}}}
			},
			path:       "/app.zip",
			wantHeader: "Authorization",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("NETRC", netrcPath)
			fs := afero.NewMemMapFs()
			require.NoError(t, afero.WriteFile(fs, netrcPath, []byte(netrcData), 0o600))
			rec, srv := newRecorder(t, func(http.ResponseWriter, *http.Request) {})
			cfg := newConfig(func(cfg *config.Configuration) { cfg.HTTP.Servers = tt.servers(srv.URL) })
			d, err := New(cfg, srv.Client(), fs)
			require.NoError(t, err)

			// Act
			err = d.Download(t.Context(), srv.URL+tt.path, nil, io.Discard)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantValue, rec.last().Get(tt.wantHeader))
		})
	}
}

func TestDownloadRedirect(t *testing.T) {
	tests := []struct {
		name       string
		security   config.Security
		location   func(origin, other string) string
		wantHeader string
		wantValue  string
	}{
		{
			name:       "another host drops basic",
			security:   config.Security{Type: config.SecurityBasic, Username: "ann", Password: secretWord},
			location:   func(_, other string) string { return other + "/final" },
			wantHeader: "Authorization",
		},
		{
			name:       "another host drops a header",
			security:   config.Security{Type: config.SecurityHeader, Header: "X-Api-Key", Value: secretWord},
			location:   func(_, other string) string { return other + "/final" },
			wantHeader: "X-Api-Key",
		},
		{
			name:       "a path outside the server drops the credential",
			security:   config.Security{Type: config.SecurityHeader, Header: "X-Api-Key", Value: secretWord},
			location:   func(origin, _ string) string { return origin + "/elsewhere/final" },
			wantHeader: "X-Api-Key",
		},
		{
			name:       "the same server keeps the credential",
			security:   config.Security{Type: config.SecurityHeader, Header: "X-Api-Key", Value: secretWord},
			location:   func(origin, _ string) string { return origin + "/repo/final" },
			wantHeader: "X-Api-Key",
			wantValue:  secretWord,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			final, other := newRecorder(t, func(http.ResponseWriter, *http.Request) {})
			otherURL := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
			var location string
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path == "/repo/start" {
					http.Redirect(w, req, location, http.StatusFound)
					return
				}
				final.record(req)
			}))
			t.Cleanup(origin.Close)
			location = tt.location(origin.URL, otherURL)
			d, err := New(newConfig(withServer("nexus", origin.URL+"/repo", tt.security)), http.DefaultClient, afero.NewMemMapFs())
			require.NoError(t, err)

			// Act
			err = d.Download(t.Context(), origin.URL+"/repo/start", nil, io.Discard)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, int32(1), final.hits.Load())
			assert.Equal(t, tt.wantValue, final.last().Get(tt.wantHeader))
		})
	}
}

// TestDownloadRedirectFailureIsRedacted checks a transport failure on a signed redirect
// target leaves its query, the signature, out of the error.
func TestDownloadRedirectFailureIsRedacted(t *testing.T) {
	// Arrange
	closed := httptest.NewServer(http.NotFoundHandler())
	target := closed.URL + "/blob?sig=SIGNATURE"
	closed.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, target, http.StatusFound)
	}))
	t.Cleanup(origin.Close)
	d, err := New(newConfig(), http.DefaultClient, afero.NewMemMapFs())
	require.NoError(t, err)

	// Act
	err = d.Download(t.Context(), origin.URL+"/app.zip?token=QUERYSECRET", nil, io.Discard)

	// Assert
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SIGNATURE")
	assert.NotContains(t, err.Error(), "QUERYSECRET")
	assert.Contains(t, err.Error(), "/blob")
}

func TestDownloadStall(t *testing.T) {
	const short = 50 * time.Millisecond
	stalled := func(w http.ResponseWriter, req *http.Request) { <-req.Context().Done() }
	tests := []struct {
		name          string
		handler       http.HandlerFunc
		dialStalls    bool
		connect, read time.Duration
		deadline      time.Duration
		wantBody      string
		wantErr       error
		wantRetryable bool
	}{
		{
			name:          "a stalled connect is retried",
			handler:       stalled,
			dialStalls:    true,
			connect:       short,
			read:          time.Minute,
			wantErr:       errStalledConnect,
			wantRetryable: true,
		},
		{
			name:          "stalled response headers are retried",
			handler:       stalled,
			connect:       time.Minute,
			read:          short,
			wantErr:       errStalledRead,
			wantRetryable: true,
		},
		{
			name: "a stalled body is retried",
			handler: func(w http.ResponseWriter, req *http.Request) {
				_, _ = io.WriteString(w, "part")
				w.(http.Flusher).Flush()
				<-req.Context().Done()
			},
			connect:       time.Minute,
			read:          short,
			wantBody:      "part",
			wantErr:       errStalledRead,
			wantRetryable: true,
		},
		{
			name: "a slow but steady body is not a stall",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				for range 4 {
					_, _ = io.WriteString(w, "x")
					w.(http.Flusher).Flush()
					time.Sleep(short / 2)
				}
			},
			connect:  time.Minute,
			read:     4 * short,
			wantBody: "xxxx",
		},
		{
			name:     "the scenario's ctx wins, not retried",
			handler:  stalled,
			connect:  time.Minute,
			read:     time.Minute,
			deadline: short,
			wantErr:  context.DeadlineExceeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(tt.handler)
			t.Cleanup(srv.Close)
			client := srv.Client()
			if tt.dialStalls {
				client = &http.Client{Transport: &http.Transport{
					DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
						<-ctx.Done()
						return nil, ctx.Err()
					},
				}}
			}
			d, err := New(newConfig(withTimeouts(tt.connect, tt.read)), client, afero.NewMemMapFs())
			require.NoError(t, err)
			ctx := t.Context()
			if tt.deadline > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, tt.deadline)
				defer cancel()
			}
			var buf bytes.Buffer

			// Act
			err = d.Download(ctx, srv.URL+"/app.zip", nil, &buf)

			// Assert
			assert.Equal(t, tt.wantBody, buf.String())
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantRetryable, errors.Is(err, workspace.ErrRetryable))
		})
	}
}

func TestDownloadAuthorized(t *testing.T) {
	tests := []struct {
		name          string
		server        *config.Security
		authorization string
		want          string
	}{
		{name: "the tool's credential is sent", authorization: "Bearer tool", want: "Bearer tool"},
		{name: "no credential", want: ""},
		{name: "a matching server wins", server: &config.Security{Type: config.SecurityBearer, Token: secretWord}, authorization: "Bearer tool", want: "Bearer " + secretWord},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, srv := newRecorder(t, func(http.ResponseWriter, *http.Request) {})
			cfg := newConfig()
			if tt.server != nil {
				cfg = newConfig(withServer("npm", srv.URL, *tt.server))
			}
			d, err := New(cfg, srv.Client(), afero.NewMemMapFs())
			require.NoError(t, err)

			// Act
			err = d.DownloadAuthorized(t.Context(), srv.URL+"/tool.tgz", tt.authorization, nil, io.Discard)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, rec.last().Get("Authorization"))
		})
	}
}

func TestDownloadAuthorizedRefusesAnInvalidValue(t *testing.T) {
	// Arrange
	rec, srv := newRecorder(t, func(http.ResponseWriter, *http.Request) {})
	d, err := New(newConfig(), srv.Client(), afero.NewMemMapFs())
	require.NoError(t, err)

	// Act
	err = d.DownloadAuthorized(t.Context(), srv.URL+"/tool.tgz", "Bearer "+secretWord+"\nX: y", nil, io.Discard)

	// Assert
	require.Error(t, err)
	assert.NotContains(t, err.Error(), secretWord)
	assert.Zero(t, rec.hits.Load())
}
