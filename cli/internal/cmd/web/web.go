// Package web renders the vocabulary as one self-contained HTML page.
package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"
)

//go:embed index.html.tmpl app.js app.css
var files embed.FS

var (
	page   = template.Must(template.ParseFS(files, "index.html.tmpl"))
	script = template.JS(mustRead("app.js"))
	style  = template.CSS(mustRead("app.css"))
)

func mustRead(name string) string {
	b, err := files.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return string(b)
}

type header struct {
	Metadata struct {
		CLI struct {
			Version string
			Hash    string
		}
		Repository string
		Engine     string
	}
}

// Render writes the page for doc, which it embeds as JSON: the page draws everything
// from it and generates the JSON and YAML downloads from it.
func Render(w io.Writer, doc any) error {
	data, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("web: the document: %w", err)
	}
	var h header
	if err := json.Unmarshal(data, &h); err != nil {
		return fmt.Errorf("web: the document is not an object: %w", err)
	}
	// json.Marshal already escapes <, > and &; escaping / as well keeps the page free
	// of any literal URL a reader could mistake for a resource it loads.
	data = bytes.ReplaceAll(data, []byte("/"), []byte(`\/`))
	err = page.Execute(w, struct {
		Version, Hash, Repository, Engine string
		Document                          template.JS
		Script                            template.JS
		Style                             template.CSS
	}{
		Version:    version(h.Metadata.CLI.Version),
		Hash:       h.Metadata.CLI.Hash,
		Repository: h.Metadata.Repository,
		Engine:     h.Metadata.Engine,
		Document:   template.JS(data),
		Script:     script,
		Style:      style,
	})
	if err != nil {
		return fmt.Errorf("web: %w", err)
	}
	return nil
}

// version prefixes a release's number with v, and leaves a name such as dev as it is.
func version(v string) string {
	if v != "" && strings.ContainsAny(v[:1], "0123456789") {
		return "v" + v
	}
	return v
}
