package app

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	cacheIndex = "no-cache"
	cacheAsset = "public, max-age=31536000, immutable"
	indexName  = "index.html"
)

// Bun's hashed names: name-<8 base-36 characters>.ext.
var contentHashedName = regexp.MustCompile(`-[0-9a-z]{8}\.[0-9a-z]+$`)

var notBuiltPage = []byte(`<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Sauron</title></head>
<body><p>The web app was not built: run make webapp/build, then build sauron again.</p></body>
</html>
`)

func Handler() gin.HandlerFunc {
	static, err := fs.Sub(embedded, "static")
	if err != nil {
		panic(err) // the embed directive guarantees the folder
	}
	return newSPAHandler(static)
}

func cacheOf(name string) string {
	if contentHashedName.MatchString(path.Base(name)) {
		return cacheAsset
	}
	return cacheIndex
}

// Writes its own 404 and 405, never a gin error, so that rest.WriteErrors does not answer for the page.
func newSPAHandler(static fs.FS) gin.HandlerFunc {
	index, err := fs.ReadFile(static, indexName)
	if err != nil {
		index = notBuiltPage
	}
	files := http.FileServerFS(static)
	return func(c *gin.Context) {
		// Resets the 404 gin presets on NoRoute, so that the page's implicit 200 stays a 200.
		c.Status(http.StatusOK)
		w, r := c.Writer, c.Request
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != indexName && err == nil {
			if info, statErr := fs.Stat(static, name); statErr == nil && !info.IsDir() {
				w.Header().Set("Cache-Control", cacheOf(name))
				files.ServeHTTP(w, r)
				return
			}
			if strings.Contains(path.Base(name), ".") {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", cacheIndex)
		http.ServeContent(w, r, indexName, time.Time{}, bytes.NewReader(index))
	}
}
