package webapp

import (
	"io/fs"
	"path"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	externalRef = regexp.MustCompile(`(?i)(?:\b(?:src|href)\s*=\s*["']?|url\(\s*["']?|@import\s+(?:url\(\s*)?["']?)(?:[a-z][a-z0-9+.-]*:)?//[^\s"')]*`)
	scriptTag   = regexp.MustCompile(`(?i)<script\b[^>]*>`)
	scriptSrc   = regexp.MustCompile(`(?i)\bsrc\s*=`)
	styleTag    = regexp.MustCompile(`(?i)<style\b[^>]*>`)
)

// outsideLoads lists what a bundle file would load from outside the server, or run inline,
// both of which `default-src 'self'` refuses.
func outsideLoads(name string, data []byte) []string {
	var found []string
	switch path.Ext(name) {
	case ".html":
		for _, tag := range scriptTag.FindAllString(string(data), -1) {
			if !scriptSrc.MatchString(tag) {
				found = append(found, tag)
			}
		}
		found = append(found, styleTag.FindAllString(string(data), -1)...)
	case ".css", ".js":
	default:
		return nil
	}
	return append(found, externalRef.FindAllString(string(data), -1)...)
}

func TestOutsideLoads(t *testing.T) {
	tests := []struct {
		name, file, data string
		want             []string
	}{
		{name: "a same-origin page loads nothing from outside", file: "index.html", data: `<link rel="stylesheet" href="/index-0v7x.css"><script type="module" crossorigin src="/index-0f.js"></script>`},
		{name: "a remote script", file: "index.html", data: `<script src="https://cdn.example.com/x.js"></script>`, want: []string{`src="https://cdn.example.com/x.js`}},
		{name: "a protocol-relative stylesheet", file: "index.html", data: `<link href='//fonts.example.com/a.css'>`, want: []string{`href='//fonts.example.com/a.css`}},
		{name: "an inline script", file: "index.html", data: `<script>alert(1)</script>`, want: []string{`<script>`}},
		{name: "an inline style", file: "index.html", data: `<style>p{}</style>`, want: []string{`<style>`}},
		{name: "a remote font in CSS", file: "a.css", data: `@font-face{src:url(https://fonts.example.com/f.woff2)}`, want: []string{`url(https://fonts.example.com/f.woff2`}},
		{name: "a remote import in CSS", file: "a.css", data: `@import "http://example.com/b.css";`, want: []string{`@import "http://example.com/b.css`}},
		{name: "a local font in CSS", file: "a.css", data: `@font-face{src:url(/inter-400.woff2) format("woff2")}`},
		{name: "a namespace URI in JS is not a load", file: "a.js", data: `createElementNS("http://www.w3.org/2000/svg","svg");e="https://react.dev/errors/"`},
		{name: "a remote href written by JS", file: "a.js", data: `l.innerHTML='<a href="https://example.com">x</a>'`, want: []string{`href="https://example.com`}},
		{name: "an inline script string in JS is not the page's", file: "a.js", data: `d.innerHTML="<script><\/script>"`},
		{name: "a font file is not scanned", file: "a.woff2", data: `src="https://example.com"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := outsideLoads(tt.file, []byte(tt.data))

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBundleLoadsNothingFromOutside(t *testing.T) {
	// Arrange
	static, err := fs.Sub(embedded, "static")
	require.NoError(t, err)
	if _, err := fs.Stat(static, indexName); err != nil {
		t.Skip("no bundle: run make webapp/build")
	}

	// Act
	found := map[string][]string{}
	err = fs.WalkDir(static, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(static, name)
		if loads := outsideLoads(name, data); len(loads) > 0 {
			found[name] = loads
		}
		return err
	})

	// Assert
	require.NoError(t, err)
	assert.Empty(t, found)
}
