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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

const (
	netrcName = "netrc"
	netrcData = "machine 127.0.0.1 login ann password one\n"

	settingsName = "settings.xml"
	repoToken    = "repo-token"
	secretWord   = "s3cr3t"
)

var errDisk = errors.New("disk full")

// noFile is the path of a host file that is never there.
const noFile = ""

// writeFiles writes files, by slash-separated path, under a new temporary directory and
// returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}
	return dir
}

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

func newFrom(cfg config.Configuration, client *http.Client, netrc, settings string) (*Downloader, error) {
	return New(cfg.HTTP, cfg.Repository.Token, cfg.Registries.Maven.Server, client, netrc, settings)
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

func TestNew(t *testing.T) {
	const host = "https://nexus.local/releases"
	tests := []struct {
		name      string
		files     map[string]string
		security  config.Security
		wantValue string
		wantMsg   string
	}{
		{
			name:      "reads the netrc file NETRC names",
			files:     map[string]string{netrcName: "machine nexus.local login ann password one\n"},
			security:  config.Security{Type: config.SecurityNetrc},
			wantValue: basicAuth("ann", "one"),
		},
		{
			name:     "a missing netrc file",
			security: config.Security{Type: config.SecurityNetrc},
			wantMsg:  `http: server "nexus": netrc file "netrc"`,
		},
		{
			name:     "no machine for the server's host",
			files:    map[string]string{netrcName: "machine other.local login ann password one\n"},
			security: config.Security{Type: config.SecurityNetrc},
			wantMsg:  `http: server "nexus": netrc file "netrc" has no machine "nexus.local"`,
		},
		{
			name:     "a machine without a login",
			files:    map[string]string{netrcName: "machine nexus.local password one\n"},
			security: config.Security{Type: config.SecurityNetrc},
			wantMsg:  `http: server "nexus": netrc file "netrc": machine "nexus.local" has no login`,
		},
		{
			name:      "reads the settings file MAVEN_SETTINGS names",
			files:     map[string]string{settingsName: serverSettings("nexus-releases", "ann", "one")},
			security:  config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantValue: basicAuth("ann", "one"),
		},
		{
			name:     "a missing settings file",
			security: config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantMsg:  `http: server "nexus": maven settings file "settings.xml"`,
		},
		{
			name:     "no <server> with the id",
			files:    map[string]string{settingsName: serverSettings("other", "ann", "one")},
			security: config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantMsg:  `http: server "nexus": maven settings file "settings.xml": no <server> "nexus-releases"`,
		},
		{
			name:     "an encrypted password",
			files:    map[string]string{settingsName: serverSettings("nexus-releases", "ann", "{one}")},
			security: config.Security{Type: config.SecurityMaven, Server: "nexus-releases"},
			wantMsg:  "encrypted password",
		},
		{
			name:      "reads no netrc file when no server needs it",
			security:  config.Security{Type: config.SecurityBearer, Token: secretWord},
			wantValue: "Bearer " + secretWord,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := writeFiles(t, tt.files)
			cfg := newConfig(withServer("nexus", host, tt.security))

			// Act
			d, err := newFrom(cfg, http.DefaultClient, filepath.Join(dir, netrcName), filepath.Join(dir, settingsName))

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, "http: ")
				assert.Contains(t, strings.ReplaceAll(err.Error(), dir+string(filepath.Separator), ""), tt.wantMsg)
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
		wantMsg     string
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
			wantMsg:  "encrypted password",
		},
		{name: "a settings file that is not XML", settings: "<settings>", wantMsg: "http: maven settings file"},
		{
			name:     "a mirror of Maven Central without an id or a url",
			settings: `<settings><mirrors><mirror><mirrorOf>*</mirrorOf></mirror></mirrors></settings>`,
			wantMsg:  `<mirror> "": http: "": not an absolute http or https URL`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			settings := filepath.Join(dir, settingsName)
			if tt.settings != "" {
				require.NoError(t, os.WriteFile(settings, []byte(tt.settings), 0o600))
			}
			cfg := newConfig()
			if tt.configure != nil {
				tt.configure(&cfg)
			}

			// Act
			d, err := newFrom(cfg, http.DefaultClient, filepath.Join(dir, netrcName), settings)

			// Assert
			require.NoError(t, err, "an unusable settings file fails the Maven steps, not the start")
			got, err := d.MavenRepository()
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				assert.NotContains(t, err.Error(), "one")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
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
	data := `<settings><mirrors><mirror><id>m</id><mirrorOf>*</mirrorOf><url>` + srv.URL + `/maven</url></mirror></mirrors>` +
		`<servers><server><id>m</id><username>ann</username><password>one</password></server></servers></settings>`
	dir := writeFiles(t, map[string]string{settingsName: data})
	d, err := newFrom(newConfig(), srv.Client(), filepath.Join(dir, netrcName), filepath.Join(dir, settingsName))
	require.NoError(t, err)
	repository, err := d.MavenRepository()
	require.NoError(t, err)

	// Act
	err = d.Download(t.Context(), repository+"/org/acme/app/1.0/app-1.0.jar", nil, io.Discard)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, basicAuth("ann", "one"), rec.last().Get("Authorization"))
}

func TestDownload(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		headers    []service.Header
		wantBody   string
		wantHeader http.Header
	}{
		{
			name:     "streams the body",
			handler:  func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") },
			wantBody: "hello",
		},
		{
			name:       "sends the step's headers",
			handler:    func(http.ResponseWriter, *http.Request) {},
			headers:    []service.Header{{Name: "accept", Value: "application/zip"}, {Name: "X-Trace", Value: "1"}},
			wantHeader: http.Header{"Accept": {"application/zip"}, "X-Trace": {"1"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, srv := newRecorder(t, tt.handler)
			d, err := newFrom(newConfig(), srv.Client(), noFile, noFile)
			require.NoError(t, err)
			var buf bytes.Buffer

			// Act
			err = d.Download(t.Context(), srv.URL+"/releases/app.zip", tt.headers, &buf)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, int32(1), rec.hits.Load())
			assert.Equal(t, tt.wantBody, buf.String())
			assert.Subset(t, rec.last(), tt.wantHeader)
		})
	}
}

func TestDownloadFailuresAreNotRetried(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		security config.Security
		w        io.Writer
		wantErr  error
		wantMsg  string
	}{
		{
			name:    "a 404 is not found",
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
			wantErr: service.ErrNotFound,
			wantMsg: "/releases/app.zip: 404 Not Found",
		},
		{
			name:     "a 401 names the server",
			handler:  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
			security: config.Security{Type: config.SecurityBearer, Token: secretWord},
			wantMsg:  `(server "nexus"): 401 Unauthorized`,
		},
		{
			name:    "a 403",
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) },
			wantMsg: "403 Forbidden",
		},
		{
			name:    "a write error",
			handler: func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello") },
			w:       failingWriter{},
			wantErr: errDisk,
			wantMsg: "disk full",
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
			d, err := newFrom(newConfig(opts...), srv.Client(), noFile, noFile)
			require.NoError(t, err)
			var w io.Writer = &bytes.Buffer{}
			if tt.w != nil {
				w = tt.w
			}

			// Act
			err = d.Download(t.Context(), srv.URL+"/releases/app.zip", nil, w)

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
			assert.NotContains(t, err.Error(), secretWord)
			assert.NotErrorIs(t, err, workspace.ErrRetryable)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
			assert.Equal(t, int32(1), rec.hits.Load())
		})
	}
}

func TestDownloadMarksTransientFailuresRetryable(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		url      func(base string) string
		wantBody string
		wantMsg  string
		wantHits int32
	}{
		{
			name:     "a 503",
			handler:  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
			wantMsg:  "503 Service Unavailable",
			wantHits: 1,
		},
		{
			name:     "a 429",
			handler:  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) },
			wantMsg:  "429 Too Many Requests",
			wantHits: 1,
		},
		{
			name: "a truncated body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				conn, buf, err := w.(http.Hijacker).Hijack()
				if err != nil {
					return
				}
				_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 10\r\n\r\nabc")
				_ = buf.Flush()
				_ = conn.Close()
			},
			wantBody: "abc",
			wantMsg:  "unexpected EOF",
			wantHits: 1,
		},
		{
			name:    "a refused connection",
			handler: func(http.ResponseWriter, *http.Request) {},
			url: func(string) string {
				closed := httptest.NewServer(http.NotFoundHandler())
				closed.Close()
				return closed.URL + "/app.zip"
			},
			wantMsg: "http: GET ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, srv := newRecorder(t, tt.handler)
			d, err := newFrom(newConfig(), srv.Client(), noFile, noFile)
			require.NoError(t, err)
			url := srv.URL + "/releases/app.zip"
			if tt.url != nil {
				url = tt.url(srv.URL)
			}
			var buf bytes.Buffer

			// Act
			err = d.Download(t.Context(), url, nil, &buf)

			// Assert
			require.ErrorIs(t, err, workspace.ErrRetryable)
			assert.ErrorContains(t, err, tt.wantMsg)
			assert.NotContains(t, err.Error(), secretWord)
			assert.Equal(t, tt.wantHits, rec.hits.Load())
			assert.Equal(t, tt.wantBody, buf.String())
		})
	}
}

func TestDownloadRedactsTheURLInEveryMessage(t *testing.T) {
	const query = "?token=" + secretWord
	tests := []struct {
		name    string
		handler http.HandlerFunc
		url     func(base string) string
		wantMsg string
	}{
		{
			name:    "a 404",
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
			wantMsg: "/releases/app.zip: 404 Not Found",
		},
		{
			name:    "a 503",
			handler: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
			wantMsg: "/releases/app.zip: 503 Service Unavailable",
		},
		{
			name: "a refused connection",
			url: func(string) string {
				closed := httptest.NewServer(http.NotFoundHandler())
				closed.Close()
				return closed.URL + "/app.zip" + query
			},
			wantMsg: "/app.zip: ",
		},
		{
			name:    "a URL that is not http",
			url:     func(string) string { return "ftp://nexus.local/app.zip" + query },
			wantMsg: `http: "ftp://nexus.local/app.zip": not an absolute http or https URL`,
		},
		{
			name: "a URL with user info",
			url: func(base string) string {
				return strings.Replace(base, "http://", "http://ann:"+secretWord+"@", 1) + "/releases/app.zip" + query
			},
			wantMsg: "http: the URL holds credentials",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			handler := tt.handler
			if handler == nil {
				handler = func(http.ResponseWriter, *http.Request) {}
			}
			_, srv := newRecorder(t, handler)
			d, err := newFrom(newConfig(), srv.Client(), noFile, noFile)
			require.NoError(t, err)
			url := srv.URL + "/releases/app.zip" + query
			if tt.url != nil {
				url = tt.url(srv.URL)
			}

			// Act
			err = d.Download(t.Context(), url, nil, io.Discard)

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
			assert.NotContains(t, err.Error(), secretWord)
			assert.NotContains(t, err.Error(), "ann")
		})
	}
}

func TestDownloadRefuses(t *testing.T) {
	tests := []struct {
		name     string
		security config.Security
		url      func(base string) string
		headers  []service.Header
		wantMsg  string
	}{
		{
			name: "a URL with user info",
			url: func(base string) string {
				return strings.Replace(base, "http://", "http://ann:"+secretWord+"@", 1) + "/releases/app.zip"
			},
			wantMsg: "http: the URL holds credentials: set them in http.servers",
		},
		{
			name:    "a URL that is not http",
			url:     func(string) string { return "ftp://nexus.local/app.zip" },
			wantMsg: `http: "ftp://nexus.local/app.zip": not an absolute http or https URL`,
		},
		{
			name:    "an Authorization header",
			headers: []service.Header{{Name: "authorization", Value: secretWord}},
			wantMsg: `http: header "Authorization": credentials go in http.servers, never in a step`,
		},
		{
			name:    "a Proxy-Authorization header",
			headers: []service.Header{{Name: "Proxy-Authorization", Value: secretWord}},
			wantMsg: `http: header "Proxy-Authorization": credentials go in http.servers, never in a step`,
		},
		{
			name:    "a Cookie header",
			headers: []service.Header{{Name: "Cookie", Value: secretWord}},
			wantMsg: `http: header "Cookie": credentials go in http.servers, never in a step`,
		},
		{
			name:     "the header the server's security sets",
			security: config.Security{Type: config.SecurityHeader, Header: "x-api-key", Value: secretWord},
			headers:  []service.Header{{Name: "X-Api-Key", Value: "mine"}},
			wantMsg:  `http: header "X-Api-Key": set by server "nexus"`,
		},
		{
			name:    "a header name that is not valid",
			headers: []service.Header{{Name: "X Trace", Value: "1"}},
			wantMsg: `http: header "X Trace": not a valid name`,
		},
		{
			name:    "a header value that is not valid",
			headers: []service.Header{{Name: "X-Trace", Value: "a\r\nInjected: " + secretWord}},
			wantMsg: `http: header "X-Trace": not a valid value`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, srv := newRecorder(t, func(http.ResponseWriter, *http.Request) {})
			opts := []func(*config.Configuration){}
			if tt.security.Type != "" {
				opts = append(opts, withServer("nexus", srv.URL+"/releases", tt.security))
			}
			d, err := newFrom(newConfig(opts...), srv.Client(), noFile, noFile)
			require.NoError(t, err)
			url := srv.URL + "/releases/app.zip"
			if tt.url != nil {
				url = tt.url(srv.URL)
			}

			// Act
			err = d.Download(t.Context(), url, tt.headers, io.Discard)

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
			assert.NotContains(t, err.Error(), secretWord)
			assert.NotErrorIs(t, err, workspace.ErrRetryable)
			assert.Zero(t, rec.hits.Load())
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
			dir := writeFiles(t, map[string]string{netrcName: netrcData})
			rec, srv := newRecorder(t, func(http.ResponseWriter, *http.Request) {})
			cfg := newConfig(func(cfg *config.Configuration) { cfg.HTTP.Servers = tt.servers(srv.URL) })
			d, err := newFrom(cfg, srv.Client(), filepath.Join(dir, netrcName), filepath.Join(dir, settingsName))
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
			d, err := newFrom(newConfig(withServer("nexus", origin.URL+"/repo", tt.security)), http.DefaultClient, noFile, noFile)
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
	d, err := newFrom(newConfig(), http.DefaultClient, noFile, noFile)
	require.NoError(t, err)

	// Act
	err = d.Download(t.Context(), origin.URL+"/app.zip?token=QUERYSECRET", nil, io.Discard)

	// Assert
	require.ErrorContains(t, err, "/blob")
	assert.NotContains(t, err.Error(), "SIGNATURE")
	assert.NotContains(t, err.Error(), "QUERYSECRET")
}

func TestDownloadStall(t *testing.T) {
	const short = 50 * time.Millisecond
	stalled := func(w http.ResponseWriter, req *http.Request) { <-req.Context().Done() }
	stalledDial := func(*httptest.Server) *http.Client {
		return &http.Client{Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
		}}
	}
	tests := []struct {
		name          string
		handler       http.HandlerFunc
		client        func(srv *httptest.Server) *http.Client
		connect, read time.Duration
		wantBody      string
		wantErr       error
	}{
		{
			name:    "a stalled connect",
			handler: stalled,
			client:  stalledDial,
			connect: short,
			read:    time.Minute,
			wantErr: errStalledConnect,
		},
		{
			name:    "stalled response headers",
			handler: stalled,
			connect: time.Minute,
			read:    short,
			wantErr: errStalledRead,
		},
		{
			name: "a stalled body",
			handler: func(w http.ResponseWriter, req *http.Request) {
				_, _ = io.WriteString(w, "part")
				w.(http.Flusher).Flush()
				<-req.Context().Done()
			},
			connect:  time.Minute,
			read:     short,
			wantBody: "part",
			wantErr:  errStalledRead,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := httptest.NewServer(tt.handler)
			t.Cleanup(srv.Close)
			client := srv.Client()
			if tt.client != nil {
				client = tt.client(srv)
			}
			d, err := newFrom(newConfig(withTimeouts(tt.connect, tt.read)), client, noFile, noFile)
			require.NoError(t, err)
			var buf bytes.Buffer

			// Act
			err = d.Download(t.Context(), srv.URL+"/app.zip", nil, &buf)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorIs(t, err, workspace.ErrRetryable)
			assert.Equal(t, tt.wantBody, buf.String())
		})
	}
}

func TestDownloadSlowButSteadyBodyIsNoStall(t *testing.T) {
	// Arrange
	const short = 50 * time.Millisecond
	_, srv := newRecorder(t, func(w http.ResponseWriter, _ *http.Request) {
		for range 4 {
			_, _ = io.WriteString(w, "x")
			w.(http.Flusher).Flush()
			time.Sleep(short / 2)
		}
	})
	d, err := newFrom(newConfig(withTimeouts(time.Minute, 4*short)), srv.Client(), noFile, noFile)
	require.NoError(t, err)
	var buf bytes.Buffer

	// Act
	err = d.Download(t.Context(), srv.URL+"/app.zip", nil, &buf)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "xxxx", buf.String())
}

func TestDownloadScenarioContextWinsOverAStall(t *testing.T) {
	// Arrange
	_, srv := newRecorder(t, func(_ http.ResponseWriter, req *http.Request) { <-req.Context().Done() })
	d, err := newFrom(newConfig(withTimeouts(time.Minute, time.Minute)), srv.Client(), noFile, noFile)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	// Act
	err = d.Download(ctx, srv.URL+"/app.zip", nil, io.Discard)

	// Assert
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, workspace.ErrRetryable)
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
			d, err := newFrom(cfg, srv.Client(), noFile, noFile)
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
	d, err := newFrom(newConfig(), srv.Client(), noFile, noFile)
	require.NoError(t, err)

	// Act
	err = d.DownloadAuthorized(t.Context(), srv.URL+"/tool.tgz", "Bearer "+secretWord+"\nX: y", nil, io.Discard)

	// Assert
	require.ErrorContains(t, err, "http: ")
	assert.NotContains(t, err.Error(), secretWord)
	assert.Zero(t, rec.hits.Load())
}
