package server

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

	"github.com/raitonbl/sauron/cli/internal/server/rest"
)

func newToken() string {
	return rand.Text()
}

// cookieName carries the port because browsers scope cookies by host alone: two servers on one
// machine would otherwise replace each other's session.
func cookieName(port int) string {
	return "sauron_session_" + strconv.Itoa(port)
}

// securityChain is rows 4-8 of the stack, in order. The Host check follows the headers so that a
// refusal still carries them; crossOrigin precedes session so that another site learns nothing of the
// session from a 401.
func securityChain(port int, token string) []gin.HandlerFunc {
	p := strconv.Itoa(port)
	return []gin.HandlerFunc{
		secure.New(secureConfig(port)),
		allowedHosts([]string{"127.0.0.1:" + p, "localhost:" + p}),
		crossOrigin(http.NewCrossOriginProtection()),
		sameOrigin([]string{"http://127.0.0.1:" + p, "http://localhost:" + p}),
		session(cookieName(port), token),
		mediaType(),
	}
}

// secureConfig sets the headers alone: the library's Host list ignores case, so allowedHosts holds it.
func secureConfig(_ int) secure.Config {
	return secure.Config{
		FrameDeny:             true,
		ContentTypeNosniff:    true,
		ContentSecurityPolicy: "default-src 'self'",
		ReferrerPolicy:        "no-referrer",
	}
}

// allowedHosts refuses a rebinding DNS name; the match is exact, case and port included.
func allowedHosts(hosts []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !slices.Contains(hosts, c.Request.Host) {
			fail(c, rest.ForbiddenOrigin())
			return
		}
		c.Next()
	}
}

func crossOrigin(p *http.CrossOriginProtection) gin.HandlerFunc {
	return func(c *gin.Context) {
		if p.Check(c.Request) != nil {
			fail(c, rest.ForbiddenOrigin())
			return
		}
		c.Next()
	}
}

// sameOrigin refuses another site's page on every method, reads and the event stream included.
func sameOrigin(origins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin, sent := c.Request.Header["Origin"]
		if sent && (len(origin) != 1 || !slices.Contains(origins, origin[0])) {
			fail(c, rest.ForbiddenOrigin())
			return
		}
		c.Next()
	}
}

func session(name, token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, rest.BasePath+"/") {
			if c.Request.Method == http.MethodGet && c.Request.URL.Query().Has("token") {
				exchange(c, name, token)
				return
			}
			c.Next()
			return
		}
		c.Writer.Header().Set("Cache-Control", "no-store")
		ck, err := c.Request.Cookie(name)
		if err != nil || !equal(ck.Value, token) {
			fail(c, rest.Unauthenticated())
			return
		}
		c.Next()
	}
}

// mediaType makes a cross-site form or text/plain post, which needs no preflight, a refusal.
func mediaType() gin.HandlerFunc {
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

// exchange swaps the printed URL's token for a cookie and redirects to the same page without it,
// so the token leaves the address bar and history. It stays valid while the process lives.
func exchange(c *gin.Context, name, token string) {
	q := c.Request.URL.Query()
	if !equal(q.Get("token"), token) {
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

func equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
