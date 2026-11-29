package server

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestNewEngine(t *testing.T) {
	page := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "page")
	})
	tests := []struct {
		name       string
		method     string
		target     string
		cookie     string
		header     http.Header
		wantStatus int
		wantCode   string
		wantPage   bool
		wantBody   string
	}{
		{name: "an API route", method: http.MethodGet, target: "/api/v1/info", cookie: cookie, wantStatus: http.StatusOK},
		{name: "unknown API path", method: http.MethodGet, target: "/api/v1/nope", cookie: cookie, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "trailing slash", method: http.MethodGet, target: "/api/v1/info/", cookie: cookie, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{
			name: "wrong method", method: http.MethodPost, target: "/api/v1/info", cookie: cookie,
			header: http.Header{"Content-Type": {"application/json"}}, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{name: "a client-side route", method: http.MethodGet, target: "/execution/01J", cookie: cookie, wantStatus: http.StatusOK, wantPage: true},
		{name: "the root", method: http.MethodGet, target: "/", cookie: cookie, wantStatus: http.StatusOK, wantPage: true},
		{name: "no cookie on the page", method: http.MethodGet, target: "/", wantStatus: http.StatusOK, wantPage: true},
		{name: "a panic is a masked 500", method: http.MethodGet, target: "/api/v1/execution/panic", cookie: cookie, wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL", wantBody: "***"},
		{
			name: "forwarded headers are ignored", method: http.MethodGet, target: "/api/v1/info", cookie: cookie,
			header: http.Header{"X-Forwarded-For": {"10.0.0.1"}, "X-Forwarded-Host": {"evil.example"}}, wantStatus: http.StatusOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			engine, err := newEngine(testPort, testToken, newFixture(t), testMask, zap.NewNop(), page)
			require.NoError(t, err)
			req := httptest.NewRequest(tt.method, tt.target, strings.NewReader("{}"))
			req.Host = testHost
			req.Header.Set("Cookie", tt.cookie)
			for k, v := range tt.header {
				req.Header[k] = v
			}
			rec := httptest.NewRecorder()

			// Act
			engine.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantCode, codeOf(rec.Body.Bytes()))
			assert.Equal(t, tt.wantPage, rec.Body.String() == "page")
			assert.Contains(t, rec.Body.String(), tt.wantBody)
			assert.Equal(t, "default-src 'self'", rec.Header().Get("Content-Security-Policy"))
			assert.Empty(t, rec.Header().Get("Location"))
			assert.NotContains(t, rec.Body.String(), testSecret)
		})
	}
}

func startServer(t *testing.T) *Server {
	t.Helper()
	s := &Server{api: newFixture(t), mask: testMask, log: zap.NewNop()}
	require.NoError(t, s.start(t.Context()))
	t.Cleanup(func() { _ = s.stop(t.Context()) })
	return s
}

func signedInClient(t *testing.T, s *Server) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := &http.Client{Jar: jar}
	resp, err := client.Get(s.URL())
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, "/", resp.Request.URL.Path)
	require.Empty(t, resp.Request.URL.RawQuery)
	return client
}

func get(t *testing.T, client *http.Client, target string) (*http.Response, string) {
	t.Helper()
	resp, err := client.Get(target)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, string(body)
}

func TestServer(t *testing.T) {
	// Arrange
	s := startServer(t)
	other := startServer(t)
	u, err := url.Parse(s.URL())
	require.NoError(t, err)
	base := "http://" + u.Host

	// Act
	client := signedInClient(t, s)
	info, _ := get(t, client, base+"/api/v1/info")
	anonymous, _ := get(t, http.DefaultClient, base+"/api/v1/info")
	route, routeBody := get(t, client, base+"/execution/01J")
	unknown, unknownBody := get(t, client, base+"/api/v1/nope")
	stopErr := s.stop(t.Context())
	_, dialErr := net.Dial("tcp", u.Host)

	// Assert
	assert.Regexp(t, `^http://127\.0\.0\.1:\d+/\?token=\S{26,}$`, s.URL())
	assert.Equal(t, "127.0.0.1", u.Hostname())
	assert.Equal(t, http.StatusOK, info.StatusCode)
	assert.Equal(t, http.StatusUnauthorized, anonymous.StatusCode)
	assert.Equal(t, http.StatusOK, route.StatusCode)
	assert.Contains(t, route.Header.Get("Content-Type"), "text/html")
	assert.NotContains(t, routeBody, `"code"`)
	assert.Equal(t, http.StatusNotFound, unknown.StatusCode)
	assert.Equal(t, "NOT_FOUND", codeOf([]byte(unknownBody)))
	assert.NotEqual(t, s.URL(), other.URL())
	assert.NotEqual(t, u.Host, strings.SplitN(strings.TrimPrefix(other.URL(), "http://"), "/", 2)[0])
	assert.NoError(t, stopErr)
	assert.True(t, errors.Is(dialErr, syscall.ECONNREFUSED), "dial after stop: %v", dialErr)
}

func TestServerStopEndsOpenEventStreams(t *testing.T) {
	// Arrange
	s := startServer(t)
	client := signedInClient(t, s)
	u, err := url.Parse(s.URL())
	require.NoError(t, err)
	resp, err := client.Get("http://" + u.Host + "/api/v1/event")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Act
	start := time.Now()
	stopErr := s.stop(t.Context())
	elapsed := time.Since(start)
	_, readErr := io.ReadAll(resp.Body)

	// Assert
	assert.NoError(t, stopErr)
	assert.Less(t, elapsed, readHeaderTimeout)
	assert.NoError(t, readErr)
}

func TestServerStopClosesIdleConnections(t *testing.T) {
	// Arrange
	s := startServer(t)
	u, err := url.Parse(s.URL())
	require.NoError(t, err)
	conn, err := net.Dial("tcp", u.Host)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	// Act
	start := time.Now()
	stopErr := s.stop(t.Context())
	elapsed := time.Since(start)

	// Assert
	assert.NoError(t, stopErr)
	assert.Less(t, elapsed, shutdownGrace+time.Second)
}
