package server

import (
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestNewRouter(t *testing.T) {
	page := func(c *gin.Context) {
		c.Data(http.StatusOK, "text/html", []byte("page"))
	}
	mcpHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("mcp"))
	})
	jsonBody := http.Header{"Content-Type": {"application/json"}}
	tests := []struct {
		name       string
		method     string
		target     string
		header     http.Header
		wantStatus int
		wantCode   string
		wantPage   bool
		wantMCP    bool
		wantBody   string
	}{
		{name: "an API route", method: http.MethodGet, target: "/api/v1/info", wantStatus: http.StatusOK},
		{name: "unknown API path", method: http.MethodGet, target: "/api/v1/nope", wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{name: "trailing slash", method: http.MethodGet, target: "/api/v1/info/", wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND"},
		{
			name: "wrong method", method: http.MethodPost, target: "/api/v1/info",
			header: http.Header{"Content-Type": {"application/json"}}, wantStatus: http.StatusNotFound, wantCode: "NOT_FOUND",
		},
		{name: "a client-side route", method: http.MethodGet, target: "/execution/01J", wantStatus: http.StatusOK, wantPage: true},
		{name: "the root", method: http.MethodGet, target: "/", wantStatus: http.StatusOK, wantPage: true},
		{name: "a panic is a masked 500", method: http.MethodGet, target: "/api/v1/execution/panic", wantStatus: http.StatusInternalServerError, wantCode: "INTERNAL", wantBody: "***"},
		{name: "GET on the MCP endpoint", method: http.MethodGet, target: "/mcp", wantStatus: http.StatusOK, wantMCP: true},
		{name: "POST on the MCP endpoint", method: http.MethodPost, target: "/mcp", header: jsonBody, wantStatus: http.StatusOK, wantMCP: true},
		{name: "DELETE on the MCP endpoint", method: http.MethodDelete, target: "/mcp", header: jsonBody, wantStatus: http.StatusOK, wantMCP: true},
		{name: "a path below the MCP endpoint is the page", method: http.MethodPost, target: "/mcp/x", header: jsonBody, wantStatus: http.StatusOK, wantPage: true},
		{
			name: "forwarded headers are ignored", method: http.MethodGet, target: "/api/v1/info",
			header: http.Header{"X-Forwarded-For": {"10.0.0.1"}, "X-Forwarded-Host": {"evil.example"}}, wantStatus: http.StatusOK,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			engine, err := newRouter(testPort, newFixture(t), mcpHandler, testMask, zap.NewNop(), page)
			require.NoError(t, err)
			req := httptest.NewRequest(tt.method, tt.target, strings.NewReader("{}"))
			req.Host = testHost
			maps.Copy(req.Header, tt.header)
			rec := httptest.NewRecorder()

			// Act
			engine.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantCode, codeOf(rec.Body.Bytes()))
			assert.Equal(t, tt.wantPage, rec.Body.String() == "page")
			assert.Equal(t, tt.wantMCP, rec.Body.String() == "mcp")
			assert.Contains(t, rec.Body.String(), tt.wantBody)
			assert.Equal(t, "default-src 'self'", rec.Header().Get("Content-Security-Policy"))
			assert.Empty(t, rec.Header().Get("Location"))
			assert.NotContains(t, rec.Body.String(), testSecret)
		})
	}
}

func startServer(t *testing.T, cfg Config) *Server {
	t.Helper()
	s := &Server{api: newFixture(t), mcp: http.NotFoundHandler(), cfg: cfg, mask: testMask, log: zap.NewNop()}
	require.NoError(t, s.start(t.Context()))
	t.Cleanup(func() { _ = s.stop(t.Context()) })
	return s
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
	s := startServer(t, Config{})
	other := startServer(t, Config{})
	u, err := url.Parse(s.URL())
	require.NoError(t, err)
	base := "http://" + u.Host

	// Act
	client := http.DefaultClient
	info, _ := get(t, client, base+"/api/v1/info")
	route, routeBody := get(t, client, base+"/execution/01J")
	unknown, unknownBody := get(t, client, base+"/api/v1/nope")
	stopErr := s.stop(t.Context())
	_, dialErr := net.Dial("tcp", u.Host)

	// Assert
	assert.Regexp(t, `^http://127\.0\.0\.1:\d+/$`, s.URL())
	assert.Equal(t, "127.0.0.1", u.Hostname())
	assert.Equal(t, http.StatusOK, info.StatusCode)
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
	s := startServer(t, Config{})
	client := http.DefaultClient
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
	s := startServer(t, Config{})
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

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	return port
}

func TestServerStartListensOnTheConfiguredPort(t *testing.T) {
	// Arrange
	port := freePort(t)

	// Act
	s := startServer(t, Config{Port: port})

	// Assert
	assert.Equal(t, "http://127.0.0.1:"+strconv.Itoa(port)+"/", s.URL())
}

func TestServerStartRefusesAPortInUse(t *testing.T) {
	// Arrange
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = taken.Close() }()
	port := taken.Addr().(*net.TCPAddr).Port
	s := &Server{api: newFixture(t), cfg: Config{Port: port}, mask: testMask, log: zap.NewNop()}

	// Act
	err = s.start(t.Context())

	// Assert
	assert.ErrorIs(t, err, syscall.EADDRINUSE)
	assert.ErrorContains(t, err, "listen on 127.0.0.1:"+strconv.Itoa(port)+": ")
	assert.Empty(t, s.URL())
}
