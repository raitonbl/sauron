package web

import (
	"encoding/json/v2"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/web/rest"
)

const (
	testPort  = 4242
	testToken = "tok"
	testHost  = "127.0.0.1:4242"
	cookie    = "sauron_session_4242=tok"
)

// Answers 200 ok on every path, as server's NoRoute does, so every path runs the security chain.
func newSecuredRouter(port int, next *bool) *gin.Engine {
	engine := gin.New()
	engine.Use(rest.WriteErrors(func(s string) string { return s }))
	engine.Use(securityChain(port, testToken)...)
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
	sessionCookie := "sauron_session_4242=tok; Path=/; HttpOnly; SameSite=Strict"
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
		wantCookie string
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
			name: "the token becomes a cookie", method: http.MethodGet, target: "/?token=tok", host: testHost,
			wantStatus: http.StatusSeeOther, wantHeader: map[string]string{"Location": "/"}, wantCookie: sessionCookie,
		},
		{
			name: "the token works on a deep link", method: http.MethodGet, target: "/execution/01J?token=tok", host: testHost,
			wantStatus: http.StatusSeeOther, wantHeader: map[string]string{"Location": "/execution/01J"}, wantCookie: sessionCookie,
		},
		{
			name: "other query parameters survive the exchange", method: http.MethodGet, target: "/execution?state=RUNNING&token=tok", host: testHost,
			wantStatus: http.StatusSeeOther, wantHeader: map[string]string{"Location": "/execution?state=RUNNING"}, wantCookie: sessionCookie,
		},
		{
			name: "a protocol-relative path stays on the server", method: http.MethodGet, target: "//evil.example/x?token=tok", host: testHost,
			wantStatus: http.StatusSeeOther, wantHeader: map[string]string{"Location": "/evil.example/x"}, wantCookie: sessionCookie,
		},
		{
			name: "a wrong token", method: http.MethodGet, target: "/?token=nope", host: testHost,
			wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHENTICATED",
		},
		{
			name: "the API without a cookie", method: http.MethodGet, target: "/api/v1/info", host: testHost,
			wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHENTICATED", wantHeader: map[string]string{"Content-Type": jsonType},
		},
		{
			name: "the API with the cookie", method: http.MethodGet, target: "/api/v1/info", host: testHost,
			header:     http.Header{"Cookie": {cookie}},
			wantStatus: http.StatusOK, wantNext: true, wantHeader: map[string]string{"Cache-Control": "no-store"},
		},
		{
			name: "the API with a wrong cookie value", method: http.MethodGet, target: "/api/v1/info", host: testHost,
			header:     http.Header{"Cookie": {"sauron_session_4242=nope"}},
			wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHENTICATED",
		},
		{
			name: "the API with another server's cookie", method: http.MethodGet, target: "/api/v1/info", host: testHost,
			header:     http.Header{"Cookie": {"sauron_session_9999=tok"}},
			wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHENTICATED",
		},
		{
			name: "the token in an API URL is not a session", method: http.MethodGet, target: "/api/v1/info?token=tok", host: testHost,
			wantStatus: http.StatusUnauthorized, wantCode: "UNAUTHENTICATED",
		},
		{
			name: "static files need no cookie", method: http.MethodGet, target: "/assets/a.js", host: testHost,
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "localhost is the server", method: http.MethodGet, target: "/api/v1/info", host: "localhost:4242",
			header:     http.Header{"Cookie": {cookie}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "rebound Host", method: http.MethodGet, target: "/api/v1/info", host: "evil.example:4242",
			header:     http.Header{"Cookie": {cookie}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
			wantHeader: headers4,
		},
		{
			name: "a host in another case", method: http.MethodGet, target: "/api/v1/info", host: "LOCALHOST:4242",
			header:     http.Header{"Cookie": {cookie}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN", wantHeader: headers4,
		},
		{
			name: "another port", method: http.MethodGet, target: "/api/v1/info", host: "127.0.0.1:1",
			header:     http.Header{"Cookie": {cookie}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a rebound Host is refused on the page too", method: http.MethodGet, target: "/", host: "evil.example:4242",
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "foreign Origin", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Origin": {"https://evil.example"}, "Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "Origin: null", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Origin": {"null"}, "Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "an empty Origin", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Origin": {""}, "Content-Type": {jsonType}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "own Origin", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Origin": {"http://127.0.0.1:4242"}, "Content-Type": {jsonType}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "own Origin by name", method: http.MethodPost, target: "/api/v1/execution", host: "localhost:4242", body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Origin": {"http://localhost:4242"}, "Content-Type": {"application/json; charset=utf-8"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "POST without application/json", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {"text/plain"}},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_BODY",
		},
		{
			name: "POST without a content type", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_BODY",
		},
		{
			name: "PATCH as merge patch", method: http.MethodPatch, target: "/api/v1/execution/01J", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {"application/merge-patch+json"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "PATCH as text", method: http.MethodPatch, target: "/api/v1/execution/01J", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {"text/plain"}},
			wantStatus: http.StatusBadRequest, wantCode: "INVALID_BODY",
		},
		{
			name: "DELETE needs no content type", method: http.MethodDelete, target: "/api/v1/execution/01J", host: testHost,
			header:     http.Header{"Cookie": {cookie}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "Host is checked before the cookie", method: http.MethodGet, target: "/api/v1/info", host: "evil.example:4242",
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a cross-site POST by Sec-Fetch-Site", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {jsonType}, "Sec-Fetch-Site": {"cross-site"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a same-site POST by Sec-Fetch-Site", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {jsonType}, "Sec-Fetch-Site": {"same-site"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a same-origin POST by Sec-Fetch-Site passes", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {jsonType}, "Sec-Fetch-Site": {"same-origin"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "a POST from localhost to 127.0.0.1", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {jsonType}, "Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN", wantHeader: headers4,
		},
		{
			name: "a POST from 127.0.0.1 to localhost", method: http.MethodPost, target: "/api/v1/execution", host: "localhost:4242", body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {jsonType}, "Origin": {"http://127.0.0.1:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a DELETE from localhost to 127.0.0.1", method: http.MethodDelete, target: "/api/v1/execution/01J", host: testHost,
			header:     http.Header{"Cookie": {cookie}, "Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a PATCH from localhost to 127.0.0.1", method: http.MethodPatch, target: "/api/v1/execution/01J", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {"application/merge-patch+json"}, "Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusForbidden, wantCode: "FORBIDDEN_ORIGIN",
		},
		{
			name: "a GET between the two hosts passes", method: http.MethodGet, target: "/api/v1/info", host: testHost,
			header:     http.Header{"Cookie": {cookie}, "Origin": {"http://localhost:4242"}},
			wantStatus: http.StatusOK, wantNext: true, wantHeader: map[string]string{"Cache-Control": "no-store"},
		},
		{
			name: "the event stream from the other host passes", method: http.MethodGet, target: "/api/v1/event", host: "localhost:4242",
			header:     http.Header{"Cookie": {cookie}, "Origin": {"http://127.0.0.1:4242"}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "a POST with neither header passes", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Cookie": {cookie}, "Content-Type": {jsonType}},
			wantStatus: http.StatusOK, wantNext: true,
		},
		{
			name: "a cross-site POST without a cookie is refused as cross-origin", method: http.MethodPost, target: "/api/v1/execution", host: testHost, body: "{}",
			header:     http.Header{"Content-Type": {jsonType}, "Sec-Fetch-Site": {"cross-site"}},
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
			assert.Equal(t, tt.wantCookie, rec.Header().Get("Set-Cookie"))
			assert.Equal(t, tt.wantNext, next)
			for k, v := range tt.wantHeader {
				assert.Equal(t, v, rec.Header().Get(k), k)
			}
		})
	}
}

func TestSessionCookieNameCarriesThePort(t *testing.T) {
	// Arrange
	var next bool
	engine := newSecuredRouter(4243, &next)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/info", nil)
	req.Host = "127.0.0.1:4243"
	req.Header.Set("Cookie", sessionCookieName(4242)+"="+testToken)
	rec := httptest.NewRecorder()

	// Act
	engine.ServeHTTP(rec, req)

	// Assert
	assert.NotEqual(t, sessionCookieName(4242), sessionCookieName(4243))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.False(t, next)
}

func TestNewSessionToken(t *testing.T) {
	// Act
	a, b := newSessionToken(), newSessionToken()

	// Assert
	assert.NotEqual(t, a, b)
	assert.GreaterOrEqual(t, len(a), 26)
}
