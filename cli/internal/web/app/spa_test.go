package app

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSPAHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	bundle := fstest.MapFS{
		"index.html":               {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app-3f9a2b7c.js":   {Data: []byte("console.log(1)")},
		"assets/logo-pnmtzq6w.png": {Data: []byte("png")},
		"licenses/react-MIT.txt":   {Data: []byte("MIT")},
		"licenses/inter-OFL.txt":   {Data: []byte("OFL")},
		"assets/short-3f9a.js":     {Data: []byte("x")},
		"assets/app-3F9A2B7C.js":   {Data: []byte("x")},
		"robots.txt":               {Data: []byte("x")},
	}
	empty := fstest.MapFS{".gitkeep": {}}
	tests := []struct {
		name, method, path string
		static             fs.FS
		wantStatus         int
		wantBody           string
		wantCache          string
		wantContentType    string
	}{
		{name: "the root serves index.html, uncached", method: http.MethodGet, path: "/", static: bundle, wantStatus: http.StatusOK, wantBody: "<title>app</title>", wantCache: "no-cache", wantContentType: "text/html"},
		{name: "a HEAD of the root is a page", method: http.MethodHead, path: "/", static: bundle, wantStatus: http.StatusOK, wantCache: "no-cache", wantContentType: "text/html"},
		{name: "index.html by name is uncached", method: http.MethodGet, path: "/index.html", static: bundle, wantStatus: http.StatusOK, wantBody: "<title>app</title>", wantCache: "no-cache", wantContentType: "text/html"},
		{name: "a hashed asset is cached for a year", method: http.MethodGet, path: "/assets/app-3f9a2b7c.js", static: bundle, wantStatus: http.StatusOK, wantBody: "console.log(1)", wantCache: "public, max-age=31536000, immutable", wantContentType: "text/javascript"},
		{name: "a hashed image is cached for a year", method: http.MethodGet, path: "/assets/logo-pnmtzq6w.png", static: bundle, wantStatus: http.StatusOK, wantBody: "png", wantCache: "public, max-age=31536000, immutable", wantContentType: "image/png"},
		{name: "a licence file is uncached", method: http.MethodGet, path: "/licenses/react-MIT.txt", static: bundle, wantStatus: http.StatusOK, wantBody: "MIT", wantCache: "no-cache", wantContentType: "text/plain"},
		{name: "a licence file with a lowercase name is uncached", method: http.MethodGet, path: "/licenses/inter-OFL.txt", static: bundle, wantStatus: http.StatusOK, wantBody: "OFL", wantCache: "no-cache", wantContentType: "text/plain"},
		{name: "a short suffix is not a hash", method: http.MethodGet, path: "/assets/short-3f9a.js", static: bundle, wantStatus: http.StatusOK, wantBody: "x", wantCache: "no-cache", wantContentType: "text/javascript"},
		{name: "an uppercase suffix is not a hash", method: http.MethodGet, path: "/assets/app-3F9A2B7C.js", static: bundle, wantStatus: http.StatusOK, wantBody: "x", wantCache: "no-cache", wantContentType: "text/javascript"},
		{name: "a file without a hash is uncached", method: http.MethodGet, path: "/robots.txt", static: bundle, wantStatus: http.StatusOK, wantBody: "x", wantCache: "no-cache", wantContentType: "text/plain"},
		{name: "a client-side route falls back to index.html", method: http.MethodGet, path: "/execution/01JDZ8", static: bundle, wantStatus: http.StatusOK, wantBody: "<title>app</title>", wantCache: "no-cache", wantContentType: "text/html"},
		{name: "a directory falls back to index.html", method: http.MethodGet, path: "/assets", static: bundle, wantStatus: http.StatusOK, wantBody: "<title>app</title>", wantCache: "no-cache", wantContentType: "text/html"},
		{name: "a missing file with an extension is 404, never HTML", method: http.MethodGet, path: "/assets/gone.js", static: bundle, wantStatus: http.StatusNotFound},
		{name: "a POST is not a page", method: http.MethodPost, path: "/", static: bundle, wantStatus: http.StatusMethodNotAllowed},
		{name: "no bundle: the placeholder names the build", method: http.MethodGet, path: "/", static: empty, wantStatus: http.StatusOK, wantBody: "make webapp/build", wantCache: "no-cache", wantContentType: "text/html"},
		{name: "no bundle: any route gets the placeholder", method: http.MethodGet, path: "/vocabulary", static: empty, wantStatus: http.StatusOK, wantBody: "make webapp/build", wantCache: "no-cache", wantContentType: "text/html"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var recorded []*gin.Error
			engine := gin.New()
			engine.Use(func(c *gin.Context) {
				c.Next()
				recorded = c.Errors
			})
			engine.NoRoute(newSPAHandler(tt.static))
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, nil)

			// Act
			engine.ServeHTTP(rec, req)

			// Assert
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Contains(t, rec.Body.String(), tt.wantBody)
			assert.Equal(t, tt.wantCache, rec.Header().Get("Cache-Control"))
			assert.Contains(t, rec.Header().Get("Content-Type"), tt.wantContentType)
			assert.NotContains(t, rec.Body.String(), "<script>")
			assert.Empty(t, recorded)
		})
	}
}

func TestStaticIsEmbedded(t *testing.T) {
	// Act
	info, err := fs.Stat(embedded, "static")

	// Assert
	require.NoError(t, err)
	assert.True(t, info.IsDir())
	assert.NotNil(t, Handler())
}
