package server

import (
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-contrib/secure"
	"github.com/gin-gonic/gin"

	"github.com/raitonbl/sauron/cli/internal/console/server/rest"
)

// The Host check follows the headers so that a refusal still carries them.
func securityChain(port int) []gin.HandlerFunc {
	p := strconv.Itoa(port)
	return []gin.HandlerFunc{
		secure.New(securityHeaders()),
		allowedHosts([]string{"127.0.0.1:" + p, "localhost:" + p}),
		crossOriginProtection(http.NewCrossOriginProtection()),
		allowedOrigins([]string{"http://127.0.0.1:" + p, "http://localhost:" + p}),
		noStoreAPI(),
		requireJSONMediaType(),
	}
}

// Sets the headers alone: the library's Host list ignores case, so allowedHosts holds it.
func securityHeaders() secure.Config {
	return secure.Config{
		FrameDeny:             true,
		ContentTypeNosniff:    true,
		ContentSecurityPolicy: "default-src 'self'",
		ReferrerPolicy:        "no-referrer",
	}
}

// Refuses a rebinding DNS name; the match is exact, case and port included.
func allowedHosts(hosts []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !slices.Contains(hosts, c.Request.Host) {
			fail(c, rest.ForbiddenOrigin())
			return
		}
		c.Next()
	}
}

func crossOriginProtection(p *http.CrossOriginProtection) gin.HandlerFunc {
	return func(c *gin.Context) {
		if p.Check(c.Request) != nil {
			fail(c, rest.ForbiddenOrigin())
			return
		}
		c.Next()
	}
}

// Refuses another site's page on every method, reads and the event stream included.
func allowedOrigins(origins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin, sent := c.Request.Header["Origin"]
		if sent && (len(origin) != 1 || !slices.Contains(origins, origin[0])) {
			fail(c, rest.ForbiddenOrigin())
			return
		}
		c.Next()
	}
}

func noStoreAPI() gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, rest.BasePath+"/") {
			c.Writer.Header().Set("Cache-Control", "no-store")
		}
		c.Next()
	}
}

// Refuses a body a cross-site form or text/plain request could send, which needs no preflight.
func requireJSONMediaType() gin.HandlerFunc {
	return func(c *gin.Context) {
		r := c.Request
		allowed := []string{"application/json"}
		switch r.Method {
		case http.MethodPatch:
			allowed = append(allowed, "application/merge-patch+json")
		case http.MethodPost, http.MethodPut, http.MethodDelete:
		default:
			c.Next()
			return
		}
		mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if r.ContentLength != 0 && (err != nil || !slices.Contains(allowed, mt)) {
			fail(c, rest.UnsupportedMediaType("the body must be "+strings.Join(allowed, " or ")))
			return
		}
		c.Next()
	}
}
