package http

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

const (
	repoHost = "repo.test"
	repoURL  = "https://" + repoHost

	originURL = "https://origin.test"
	otherURL  = "https://other.test"
	closedURL = "https://closed.test"

	netrcName = "netrc"
	netrcData = "machine repo.test login ann password one\n"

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

// newRecorder answers every request through respond and records those to repoURL.
func newRecorder(t *testing.T, respond responder) (*recorder, *http.Client) {
	t.Helper()
	rec := &recorder{}
	rt := newRoundTripper(t)
	rt.On("RoundTrip", mock.Anything).Return(func(r *http.Request) (*http.Response, error) {
		connected(r)
		if r.URL.Host == repoHost {
			rec.record(r)
		}
		return respond(r)
	})
	return rec, &http.Client{Transport: rt}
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
	rec, client := newRecorder(t, response(http.StatusOK, "jar"))
	data := `<settings><mirrors><mirror><id>m</id><mirrorOf>*</mirrorOf><url>` + repoURL + `/maven</url></mirror></mirrors>` +
		`<servers><server><id>m</id><username>ann</username><password>one</password></server></servers></settings>`
	dir := writeFiles(t, map[string]string{settingsName: data})
	d, err := newFrom(newConfig(), client, filepath.Join(dir, netrcName), filepath.Join(dir, settingsName))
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
		respond    responder
		headers    []service.Header
		wantBody   string
		wantHeader http.Header
	}{
		{
			name:     "streams the body",
			respond:  response(http.StatusOK, "hello"),
			wantBody: "hello",
		},
		{
			name:       "sends the step's headers",
			respond:    response(http.StatusOK, ""),
			headers:    []service.Header{{Name: "accept", Value: "application/zip"}, {Name: "X-Trace", Value: "1"}},
			wantHeader: http.Header{"Accept": {"application/zip"}, "X-Trace": {"1"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, client := newRecorder(t, tt.respond)
			d, err := newFrom(newConfig(), client, noFile, noFile)
			require.NoError(t, err)
			var buf bytes.Buffer

			// Act
			err = d.Download(t.Context(), repoURL+"/releases/app.zip", tt.headers, &buf)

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
		respond  responder
		security config.Security
		w        io.Writer
		wantErr  error
		wantMsg  string
	}{
		{
			name:    "a 404 is not found",
			respond: response(http.StatusNotFound, ""),
			wantErr: service.ErrNotFound,
			wantMsg: "/releases/app.zip: 404 Not Found",
		},
		{
			name:     "a 401 names the server",
			respond:  response(http.StatusUnauthorized, ""),
			security: config.Security{Type: config.SecurityBearer, Token: secretWord},
			wantMsg:  `(server "nexus"): 401 Unauthorized`,
		},
		{
			name:    "a 403",
			respond: response(http.StatusForbidden, ""),
			wantMsg: "403 Forbidden",
		},
		{
			name:    "a write error",
			respond: response(http.StatusOK, "hello"),
			w:       failingWriter{},
			wantErr: errDisk,
			wantMsg: "disk full",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, client := newRecorder(t, tt.respond)
			opts := []func(*config.Configuration){}
			if tt.security.Type != "" {
				opts = append(opts, withServer("nexus", repoURL+"/releases", tt.security))
			}
			d, err := newFrom(newConfig(opts...), client, noFile, noFile)
			require.NoError(t, err)
			var w io.Writer = &bytes.Buffer{}
			if tt.w != nil {
				w = tt.w
			}

			// Act
			err = d.Download(t.Context(), repoURL+"/releases/app.zip", nil, w)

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
		respond  responder
		url      func(base string) string
		wantBody string
		wantMsg  string
		wantHits int32
	}{
		{
			name:     "a 503",
			respond:  response(http.StatusServiceUnavailable, ""),
			wantMsg:  "503 Service Unavailable",
			wantHits: 1,
		},
		{
			name:     "a 429",
			respond:  response(http.StatusTooManyRequests, ""),
			wantMsg:  "429 Too Many Requests",
			wantHits: 1,
		},
		{
			name: "a truncated body",
			respond: func(r *http.Request) (*http.Response, error) {
				res, _ := response(http.StatusOK, "")(r)
				res.ContentLength = 10
				res.Body = &chunks{parts: []string{"abc"}, end: io.ErrUnexpectedEOF}
				return res, nil
			},
			wantBody: "abc",
			wantMsg:  "unexpected EOF",
			wantHits: 1,
		},
		{
			name:    "a refused connection",
			respond: fails(errRefused),
			url:     func(string) string { return closedURL + "/app.zip" },
			wantMsg: "http: GET ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rec, client := newRecorder(t, tt.respond)
			d, err := newFrom(newConfig(), client, noFile, noFile)
			require.NoError(t, err)
			url := repoURL + "/releases/app.zip"
			if tt.url != nil {
				url = tt.url(repoURL)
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
		respond responder
		url     func(base string) string
		wantMsg string
	}{
		{
			name:    "a 404",
			respond: response(http.StatusNotFound, ""),
			wantMsg: "/releases/app.zip: 404 Not Found",
		},
		{
			name:    "a 503",
			respond: response(http.StatusServiceUnavailable, ""),
			wantMsg: "/releases/app.zip: 503 Service Unavailable",
		},
		{
			name:    "a refused connection",
			respond: fails(errRefused),
			url:     func(string) string { return closedURL + "/app.zip" + query },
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
				return strings.Replace(base, "https://", "https://ann:"+secretWord+"@", 1) + "/releases/app.zip" + query
			},
			wantMsg: "http: the URL holds credentials",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			respond := tt.respond
			if respond == nil {
				respond = response(http.StatusOK, "")
			}
			_, client := newRecorder(t, respond)
			d, err := newFrom(newConfig(), client, noFile, noFile)
			require.NoError(t, err)
			url := repoURL + "/releases/app.zip" + query
			if tt.url != nil {
				url = tt.url(repoURL)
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
				return strings.Replace(base, "https://", "https://ann:"+secretWord+"@", 1) + "/releases/app.zip"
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
			rec, client := newRecorder(t, response(http.StatusOK, ""))
			opts := []func(*config.Configuration){}
			if tt.security.Type != "" {
				opts = append(opts, withServer("nexus", repoURL+"/releases", tt.security))
			}
			d, err := newFrom(newConfig(opts...), client, noFile, noFile)
			require.NoError(t, err)
			url := repoURL + "/releases/app.zip"
			if tt.url != nil {
				url = tt.url(repoURL)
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
				return map[string]config.Server{"nexus": {URL: strings.Replace(base, "https://", "http://", 1), Security: config.Security{Type: config.SecurityBearer, Token: secretWord}}}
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
			rec, client := newRecorder(t, response(http.StatusOK, ""))
			cfg := newConfig(func(cfg *config.Configuration) { cfg.HTTP.Servers = tt.servers(repoURL) })
			d, err := newFrom(cfg, client, filepath.Join(dir, netrcName), filepath.Join(dir, settingsName))
			require.NoError(t, err)

			// Act
			err = d.Download(t.Context(), repoURL+tt.path, nil, io.Discard)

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
			final := &recorder{}
			location := tt.location(originURL, otherURL)
			rt := newRoundTripper(t)
			rt.On("RoundTrip", request(http.MethodGet, "origin.test/repo/start")).Return(redirect(location))
			rt.On("RoundTrip", mock.Anything).Return(func(r *http.Request) (*http.Response, error) {
				connected(r)
				final.record(r)
				return response(http.StatusOK, "")(r)
			})
			d, err := newFrom(newConfig(withServer("nexus", originURL+"/repo", tt.security)), &http.Client{Transport: rt}, noFile, noFile)
			require.NoError(t, err)

			// Act
			err = d.Download(t.Context(), originURL+"/repo/start", nil, io.Discard)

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
	rt := newRoundTripper(t)
	rt.On("RoundTrip", request(http.MethodGet, "origin.test/app.zip")).Return(redirect(closedURL + "/blob?sig=SIGNATURE"))
	rt.On("RoundTrip", request(http.MethodGet, "closed.test/blob")).Return(fails(errRefused))
	d, err := newFrom(newConfig(), &http.Client{Transport: rt}, noFile, noFile)
	require.NoError(t, err)

	// Act
	err = d.Download(t.Context(), originURL+"/app.zip?token=QUERYSECRET", nil, io.Discard)

	// Assert
	require.ErrorContains(t, err, "/blob")
	assert.NotContains(t, err.Error(), "SIGNATURE")
	assert.NotContains(t, err.Error(), "QUERYSECRET")
}

func TestDownloadStall(t *testing.T) {
	const short = 50 * time.Millisecond
	tests := []struct {
		name          string
		respond       responder
		connect, read time.Duration
		wantBody      string
		wantErr       error
	}{
		{
			name: "a stalled connect",
			respond: func(r *http.Request) (*http.Response, error) {
				httptrace.ContextClientTrace(r.Context()).GetConn(r.URL.Host)
				return blocked(r)
			},
			connect: short,
			read:    time.Minute,
			wantErr: errStalledConnect,
		},
		{
			name: "stalled response headers",
			respond: func(r *http.Request) (*http.Response, error) {
				connected(r)
				return blocked(r)
			},
			connect: time.Minute,
			read:    short,
			wantErr: errStalledRead,
		},
		{
			name: "a stalled body",
			respond: func(r *http.Request) (*http.Response, error) {
				connected(r)
				res, _ := response(http.StatusOK, "")(r)
				res.Body = &chunks{parts: []string{"part"}, ctx: r.Context()}
				return res, nil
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
			rt := newRoundTripper(t)
			rt.On("RoundTrip", mock.Anything).Return(tt.respond)
			d, err := newFrom(newConfig(withTimeouts(tt.connect, tt.read)), &http.Client{Transport: rt}, noFile, noFile)
			require.NoError(t, err)
			var buf bytes.Buffer

			// Act
			err = d.Download(t.Context(), repoURL+"/app.zip", nil, &buf)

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
	_, client := newRecorder(t, func(r *http.Request) (*http.Response, error) {
		res, _ := response(http.StatusOK, "")(r)
		res.Body = &chunks{parts: []string{"x", "x", "x", "x"}, pause: short / 2, end: io.EOF}
		return res, nil
	})
	d, err := newFrom(newConfig(withTimeouts(time.Minute, 4*short)), client, noFile, noFile)
	require.NoError(t, err)
	var buf bytes.Buffer

	// Act
	err = d.Download(t.Context(), repoURL+"/app.zip", nil, &buf)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "xxxx", buf.String())
}

func TestDownloadScenarioContextWinsOverAStall(t *testing.T) {
	// Arrange
	_, client := newRecorder(t, blocked)
	d, err := newFrom(newConfig(withTimeouts(time.Minute, time.Minute)), client, noFile, noFile)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	// Act
	err = d.Download(ctx, repoURL+"/app.zip", nil, io.Discard)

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
			rec, client := newRecorder(t, response(http.StatusOK, ""))
			cfg := newConfig()
			if tt.server != nil {
				cfg = newConfig(withServer("npm", repoURL, *tt.server))
			}
			d, err := newFrom(cfg, client, noFile, noFile)
			require.NoError(t, err)

			// Act
			err = d.DownloadAuthorized(t.Context(), repoURL+"/tool.tgz", tt.authorization, nil, io.Discard)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, rec.last().Get("Authorization"))
		})
	}
}

func TestDownloadAuthorizedRefusesAnInvalidValue(t *testing.T) {
	// Arrange
	rec, client := newRecorder(t, response(http.StatusOK, ""))
	d, err := newFrom(newConfig(), client, noFile, noFile)
	require.NoError(t, err)

	// Act
	err = d.DownloadAuthorized(t.Context(), repoURL+"/tool.tgz", "Bearer "+secretWord+"\nX: y", nil, io.Discard)

	// Assert
	require.ErrorContains(t, err, "http: ")
	assert.NotContains(t, err.Error(), secretWord)
	assert.Zero(t, rec.hits.Load())
}

type responder = func(*http.Request) (*http.Response, error)

var errRefused = &net.OpError{Op: "dial", Net: "tcp", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}}

func newRoundTripper(t *testing.T) *MockBasedRoundTripper {
	t.Helper()
	rt := &MockBasedRoundTripper{}
	rt.Test(t)
	return rt
}

// request matches a request by method and target: a path ("/api/v1/..."), or host and path
// ("blob.test/signed/2"). The query is ignored.
func request(method, target string) any {
	return mock.MatchedBy(func(r *http.Request) bool {
		if r.Method != method {
			return false
		}
		if strings.HasPrefix(target, "/") {
			return r.URL.Path == target
		}
		return r.URL.Host+r.URL.Path == target
	})
}

// response answers status with body, built anew per call.
func response(status int, body string) responder {
	return func(r *http.Request) (*http.Response, error) {
		reader := io.NopCloser(strings.NewReader(body))
		if body == "" {
			reader = http.NoBody
		}
		return &http.Response{
			StatusCode:    status,
			Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
			Proto:         "HTTP/1.1",
			Header:        http.Header{},
			Body:          reader,
			ContentLength: int64(len(body)),
			Request:       r,
		}, nil
	}
}

// redirect answers 302 to location, which http.Client follows above the transport.
func redirect(location string) responder {
	return func(r *http.Request) (*http.Response, error) {
		res, _ := response(http.StatusFound, "")(r)
		res.Header.Set("Location", location)
		return res, nil
	}
}

// fails is a transport error: the dial, the connection or the TLS handshake failed.
func fails(err error) responder {
	return func(*http.Request) (*http.Response, error) { return nil, err }
}

// blocked never answers: it waits for the request's context to end.
func blocked(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

// connected fires the trace hooks http.Transport fires around getting a connection,
// which the downloader's watchdog arms on. The stalled-connect row calls only GetConn.
func connected(r *http.Request) {
	trace := httptrace.ContextClientTrace(r.Context())
	trace.GetConn(r.URL.Host)
	trace.GotConn(httptrace.GotConnInfo{})
}

// chunks is a response body read in parts: each Read returns the next part, after pause;
// then, with ctx set, Read blocks until ctx ends and returns its error (a stalled body);
// otherwise it returns end (io.EOF for a whole body, io.ErrUnexpectedEOF for one cut short,
// as the transport reports a connection closed before Content-Length).
type chunks struct {
	parts []string
	pause time.Duration
	ctx   context.Context
	end   error
}

func (c *chunks) Read(p []byte) (int, error) {
	if len(c.parts) == 0 {
		if c.ctx != nil {
			<-c.ctx.Done()
			return 0, c.ctx.Err()
		}
		return 0, c.end
	}
	time.Sleep(c.pause)
	n := copy(p, c.parts[0])
	c.parts[0] = c.parts[0][n:]
	if c.parts[0] == "" {
		c.parts = c.parts[1:]
	}
	return n, nil
}

func (c *chunks) Close() error { return nil }
