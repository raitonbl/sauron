package web

import (
	"crypto/rand"
	"crypto/subtle"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-contrib/secure"
	"github.com/gin-gonic/gin"

	"github.com/raitonbl/sauron/cli/internal/web/rest"
)

func newSessionToken() string {
	return rand.Text()
}

// Carries the port because browsers scope cookies by host alone: two servers on one
// machine would otherwise replace each other's session.
func sessionCookieName(port int) string {
	return "sauron_session_" + strconv.Itoa(port)
}

// The Host check follows the headers so that a refusal still carries them; the cross-origin check precedes the session
// so that another site learns nothing of the session from a 401.
func securityChain(port int, token string) []gin.HandlerFunc {
	p := strconv.Itoa(port)
	return []gin.HandlerFunc{
		secure.New(securityHeaders()),
		allowedHosts([]string{"127.0.0.1:" + p, "localhost:" + p}),
		crossOriginProtection(http.NewCrossOriginProtection()),
		allowedOrigins([]string{"http://127.0.0.1:" + p, "http://localhost:" + p}),
		requireSession(sessionCookieName(port), token),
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

func requireSession(name, token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, rest.BasePath+"/") {
			if c.Request.Method == http.MethodGet && c.Request.URL.Query().Has("token") {
				exchangeTokenForCookie(c, name, token)
				return
			}
			c.Next()
			return
		}
		c.Writer.Header().Set("Cache-Control", "no-store")
		ck, err := c.Request.Cookie(name)
		if err != nil || !constantTimeEqual(ck.Value, token) {
			fail(c, rest.Unauthenticated())
			return
		}
		c.Next()
	}
}

// Makes a cross-site form or text/plain post, which needs no preflight, a refusal.
func requireJSONMediaType() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, rest.BasePath+"/") {
			c.Next()
			return
		}
		var err error
		switch c.Request.Method {
		case http.MethodPost:
			err = checkMediaType(c.Request, "application/json")
		case http.MethodPatch:
			err = checkMediaType(c.Request, "application/json", "application/merge-patch+json")
		}
		if err != nil {
			fail(c, err)
			return
		}
		c.Next()
	}
}

// Swaps the printed URL's token for a cookie and redirects to the same page without it,
// so the token leaves the address bar and history. It stays valid while the process lives.
func exchangeTokenForCookie(c *gin.Context, name, token string) {
	q := c.Request.URL.Query()
	if !constantTimeEqual(q.Get("token"), token) {
		fail(c, rest.Unauthenticated())
		return
	}
	q.Del("token")
	// A path such as //evil.example would redirect off the server.
	location := "/" + strings.TrimLeft(c.Request.URL.EscapedPath(), "/\\")
	if len(q) > 0 {
		location += "?" + q.Encode()
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	c.Redirect(http.StatusSeeOther, location)
	c.Abort()
}

func checkMediaType(r *http.Request, allowed ...string) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !slices.Contains(allowed, mt) {
		return rest.InvalidBody("the body must be " + strings.Join(allowed, " or "))
	}
	return nil
}

func constantTimeEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
