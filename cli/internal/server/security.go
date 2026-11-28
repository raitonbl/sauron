package server

import (
	"crypto/rand"
	"crypto/subtle"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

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

// secure runs on every route (NoRoute included): headers, Host/Origin, the token exchange, the API's cookie and content type.
func secure(port int, token string, mask rest.Mask) gin.HandlerFunc {
	p := strconv.Itoa(port)
	hosts := []string{"127.0.0.1:" + p, "localhost:" + p}
	origins := []string{"http://127.0.0.1:" + p, "http://localhost:" + p}
	name := cookieName(port)
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Content-Security-Policy", "default-src 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		if !fromServer(c.Request, hosts, origins) {
			rest.Abort(c, mask, rest.ForbiddenOrigin())
			return
		}
		api := strings.HasPrefix(c.Request.URL.Path, rest.BasePath+"/")
		if !api && c.Request.Method == http.MethodGet && c.Request.URL.Query().Has("token") {
			exchange(c, mask, name, token)
			return
		}
		if api {
			h.Set("Cache-Control", "no-store")
			if err := checkAPI(c.Request, name, token); err != nil {
				rest.Abort(c, mask, err)
				return
			}
		}
		c.Next()
	}
}

// fromServer refuses a rebinding DNS name (Host) and another site's page (Origin, when sent).
func fromServer(r *http.Request, hosts, origins []string) bool {
	if !slices.Contains(hosts, r.Host) {
		return false
	}
	origin, sent := r.Header["Origin"]
	return !sent || (len(origin) == 1 && slices.Contains(origins, origin[0]))
}

// exchange swaps the printed URL's token for a cookie and redirects to the same page without it,
// so the token leaves the address bar and history. It stays valid while the process lives.
func exchange(c *gin.Context, mask rest.Mask, name, token string) {
	q := c.Request.URL.Query()
	if !equal(q.Get("token"), token) {
		rest.Abort(c, mask, rest.Unauthenticated())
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

func checkAPI(r *http.Request, name, token string) error {
	ck, err := r.Cookie(name)
	if err != nil || !equal(ck.Value, token) {
		return rest.Unauthenticated()
	}
	switch r.Method {
	case http.MethodPost:
		return mediaType(r, "application/json")
	case http.MethodPatch:
		return mediaType(r, "application/json", "application/merge-patch+json")
	default:
		return nil
	}
}

// mediaType makes a cross-site form or text/plain post, which needs no preflight, a refusal.
func mediaType(r *http.Request, allowed ...string) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !slices.Contains(allowed, mt) {
		return rest.InvalidBody("the body must be " + strings.Join(allowed, " or "))
	}
	return nil
}

func equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
