package server

import (
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/console/server/rest"
)

const (
	testPort = 4242
	testHost = "127.0.0.1:4242"
)

// Answers 200 ok on every path, as server's NoRoute does, so every path runs the security chain.
func newSecuredRouter(port int, next *bool) *gin.Engine {
	engine := gin.New()
	engine.Use(rest.WriteErrors(func(s string) string { return s }))
	engine.Use(securityChain(port)...)
	engine.NoRoute(func(c *gin.Context) {
		*next = true
		c.String(http.StatusOK, "ok")
	})
	return engine
}

func codeOf(body []byte) string {
	var b struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &b)
	return b.Code
}

func TestSecurity(t *testing.T) {
	const jsonType = "application/json"
	headers4 := map[string]string{
		"Content-Security-Policy": "default-src 'self'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"X-Frame-Options":         "DENY",
	}
	tests := []struct {
		name       string
		method     string
		target     string
		host       string
		header     http.Header
		body       string
		wantStatus int
		wantCode   string
		wantHeader map[string]string
		wantNext   bool
	}{
		{
			name: "headers on every response", method: http.MethodGet, target: "/", host: testHost,
			wantStatus: http.StatusOK, wantNext: true,
			wantHeader: map[string]string{
				"Content-Security-Policy": "default-src 'self'",
				"X-Content-Type-Options":  "nosniff",
				"Referrer-Policy":         "no-referrer",
				"X-Frame-Options":         "DENY",
				"Cache-Control":           "",
			},
		},
		{
			name: "the API is not cached", method: http.MethodGet, target: "/api/v1/info", host: testHost,
			wantStatus: http.StatusOK, wantNext: true, wantHeader: map[string]string{"Cache-Control": "no-store"},
		},
		{
			name: "localhost is the server", method: http.MethodGet, target: "/api/v1/info", host: "localhost:4242",
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "rebound Host", method: http.MethodGet, target: "/api/v1/info", host: "evil.example:4242",
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
			wantHeader: headers4,
		},
		{
			name: "a host in another case", method: http.MethodGet, target: "/api/v1/info", host: "LOCALHOST:4242",
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN", wantHeader: headers4,
		},
		{
			name: "another port", method: http.MethodGet, target: "/api/v1/info", host: "127.0.0.1:1",
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a rebound Host is refused on the page too", method: http.MethodGet, target: "/", host: "evil.example:4242",
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "foreign Origin", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Origin": {"https://evil.example"}, "Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "Origin: null", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Origin": {"null"}, "Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "an empty Origin", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Origin": {""}, "Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "own Origin", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Origin": {"http://127.0.0.1:4242"}, "Content-Type": {jsonType}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "own Origin by name", method: http.MethodPost, target: "/api/v1/execution", host: "localhost:4242", body: "{}",
			header:     http.Header{"Origin": {"http://localhost:4242"}, "Content-Type": {"application/json; charset=utf-8"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "POST without application/json", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {"text/plain"}},
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE", wantHeader: map[string]string{"Content-Type": jsonType},
		},
		{
			name: "POST without a content type", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE", wantHeader: map[string]string{"Content-Type": jsonType},
		},
		{
			name: "a form POST", method: http.MethodPost, target: "/api/v1/validation", host: testHost, body: "project=features",
			header:     http.Header{"Content-Type": {"application/x-www-form-urlencoded"}},
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE",
		},
		{
			name: "a POST without a body needs no content type", method: http.MethodPost, target: "/api/v1/execution", host: testHost,
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "PUT as text", method: http.MethodPut, target: "/api/v1/execution/01J", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {"text/plain"}},
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE",
		},
		{
			name: "DELETE with a text body", method: http.MethodDelete, target: "/api/v1/execution/01J", host: testHost, body: "x",
			header:     http.Header{"Content-Type": {"text/plain"}},
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE",
		},
		{
			name: "a page POST as text", method: http.MethodPost, target: "/", host: testHost, body: "x",
			header:     http.Header{"Content-Type": {"text/plain"}},
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE",
		},
		{
			name: "PATCH as merge patch", method: http.MethodPatch, target: "/api/v1/execution/01J", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {"application/merge-patch+json"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "PATCH as text", method: http.MethodPatch, target: "/api/v1/execution/01J", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {"text/plain"}},
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE", wantHeader: map[string]string{"Content-Type": jsonType},
		},
		{
			name: "DELETE needs no content type", method: http.MethodDelete, target: "/api/v1/execution/01J", host: testHost,
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "a cross-site POST by Sec-Fetch-Site", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Sec-Fetch-Site": {"cross-site"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a same-site POST by Sec-Fetch-Site", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Sec-Fetch-Site": {"same-site"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a same-origin POST by Sec-Fetch-Site passes", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Sec-Fetch-Site": {"same-origin"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "a POST from localhost to 127.0.0.1", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN", wantHeader: headers4,
		},
		{
			name: "a POST from 127.0.0.1 to localhost", method: http.MethodPost, target: "/api/v1/execution", host: "localhost:4242", body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Origin": {"http://127.0.0.1:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a DELETE from localhost to 127.0.0.1", method: http.MethodDelete, target: "/api/v1/execution/01J", host: testHost,
			header:     http.Header{"Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a PATCH from localhost to 127.0.0.1", method: http.MethodPatch, target: "/api/v1/execution/01J", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {"application/merge-patch+json"}, "Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a GET between the two hosts passes", method: http.MethodGet, target: "/api/v1/info", host: testHost,
			header:     http.Header{"Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusOK, wantNext: true, wantHeader: map[string]string{"Cache-Control": "no-store"},
		},
		{
			name: "the event stream from the other host passes", method: http.MethodGet, target: "/api/v1/event", host: "localhost:4242",
			header:     http.Header{"Origin": {"http://127.0.0.1:4242"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "a POST with neither header passes", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "the MCP endpoint: a rebound Host", method: http.MethodPost, target: "/mcp", host: "evil.example:4242", body: "{}",
			header:     http.Header{"Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN", wantHeader: headers4,
		},
		{
			name: "the MCP endpoint: another port", method: http.MethodPost, target: "/mcp", host: "localhost:4243", body: "{}",
			header:     http.Header{"Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "the MCP endpoint: a foreign Origin", method: http.MethodPost, target: "/mcp", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Origin": {"http://evil.example"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "the MCP endpoint: a POST as text", method: http.MethodPost, target: "/mcp", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {"text/plain"}},
			wantStatus: http.StatusUnsupportedMediaType, wantCode: "UNSUPPORTED_MEDIA_TYPE",
		},
		{
			name: "the MCP endpoint: a JSON POST with no Origin passes, with the headers", method: http.MethodPost, target: "/mcp", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Accept": {"application/json, text/event-stream"}},
			wantStatus: http.StatusOK, wantNext: true, wantHeader: headers4,
		},
		{
			name: "a cross-site POST is refused as cross-origin before its media type", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {"text/plain"}, "Sec-Fetch-Site": {"cross-site"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var next bool
			engine := newSecuredRouter(testPort, &next)
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.target, strings.NewReader(tt.body))
			req.Host = tt.host
			maps.Copy(req.Header, tt.header)
			rec := httptest.NewRecorder()

			// Act
			engine.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantCode, codeOf(rec.Body.Bytes()))
			assert.Equal(t, tt.wantNext, next)
			for k, v := range tt.wantHeader {
				assert.Equal(t, v, rec.Header().Get(k), k)
			}
		})
	}
}
