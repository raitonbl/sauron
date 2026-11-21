// Package manifest edits the version a project's manifest declares: the version of
// an npm package or a maven project, and the go and toolchain directives of a go.mod.
// Each edit changes only what it sets and keeps the rest of the file as it was, so the
// commit a scenario makes shows one line changed.
package manifest

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"

	"golang.org/x/mod/modfile"
)

// ErrNoVersion is returned for a manifest that declares no version to replace.
var ErrNoVersion = errors.New("manifest: no version declared")

// ErrInvalid is returned for a manifest that cannot be read, or a version it cannot hold.
var ErrInvalid = errors.New("manifest: invalid")

// Editor sets one version in one kind of manifest.
type Editor struct {
	// Name says what the editor sets, for error messages.
	Name string
	// Path is where the manifest sits when a sentence names no path.
	Path string
	// Edit returns content with the version set to version.
	Edit func(content []byte, version string) ([]byte, error)
}

// The editors of the staging sentences.
var (
	NpmVersion   = Editor{Name: "npm package version", Path: "package.json", Edit: npmVersion}
	MavenVersion = Editor{Name: "maven project version", Path: "pom.xml", Edit: mavenVersion}
	GoVersion    = Editor{Name: "go version", Path: "go.mod", Edit: goVersion}
	GoToolchain  = Editor{Name: "go toolchain", Path: "go.mod", Edit: goToolchain}
)

// npmVersion sets the top-level "version" of a package.json.
func npmVersion(content []byte, version string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(content))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("%w: package.json is not a JSON object", ErrInvalid)
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: package.json: %w", ErrInvalid, err)
		}
		keyEnd := dec.InputOffset()
		if key != "version" {
			if err := skipValue(dec); err != nil {
				return nil, fmt.Errorf("%w: package.json: %w", ErrInvalid, err)
			}
			continue
		}
		if v, err := dec.Token(); err != nil {
			return nil, fmt.Errorf("%w: package.json: %w", ErrInvalid, err)
		} else if _, ok := v.(string); !ok {
			return nil, fmt.Errorf("%w: the version of package.json is not a string", ErrInvalid)
		}
		end := dec.InputOffset()
		start := keyEnd + int64(bytes.IndexByte(content[keyEnd:end], '"'))
		quoted, err := json.Marshal(version)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return splice(content, start, end, quoted), nil
	}
	return nil, fmt.Errorf("%w: package.json has no version", ErrNoVersion)
}

// skipValue reads past the next value, nested objects and arrays included.
func skipValue(dec *json.Decoder) error {
	depth := 0
	for {
		t, err := dec.Token()
		if err != nil {
			return err //nolint:wrapcheck // wrapped by the caller
		}
		switch t {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		if depth == 0 {
			return nil
		}
	}
}

// mavenVersion sets the <version> that is a direct child of <project>, never the one
// of <parent> or of a dependency.
func mavenVersion(content []byte, version string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(content))
	var path []string
	for {
		t, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: pom.xml has no project version; it may inherit its parent's", ErrNoVersion)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: pom.xml: %w", ErrInvalid, err)
		}
		switch e := t.(type) {
		case xml.StartElement:
			path = append(path, e.Name.Local)
			if len(path) == 2 && path[0] == "project" && path[1] == "version" {
				return replaceText(dec, content, version)
			}
		case xml.EndElement:
			path = path[:len(path)-1]
		}
	}
}

// replaceText replaces the text of the element dec has just opened.
func replaceText(dec *xml.Decoder, content []byte, version string) ([]byte, error) {
	start := dec.InputOffset()
	if t, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("%w: pom.xml: %w", ErrInvalid, err)
	} else if _, ok := t.(xml.CharData); !ok {
		return nil, fmt.Errorf("%w: the project version of pom.xml is empty", ErrNoVersion)
	}
	end := dec.InputOffset()
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(version)); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return splice(content, start, end, escaped.Bytes()), nil
}

// goVersion sets the go directive of a go.mod, adding it when there is none.
func goVersion(content []byte, version string) ([]byte, error) {
	return editGoMod(content, func(f *modfile.File) error { return f.AddGoStmt(version) })
}

// goToolchain sets the toolchain directive of a go.mod, adding it when there is none.
// The version is a toolchain name, such as go1.24.2.
func goToolchain(content []byte, version string) ([]byte, error) {
	return editGoMod(content, func(f *modfile.File) error { return f.AddToolchainStmt(version) })
}

func editGoMod(content []byte, edit func(*modfile.File) error) ([]byte, error) {
	f, err := modfile.Parse("go.mod", content, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := edit(f); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	out, err := f.Format()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return out, nil
}

// splice returns content with content[start:end] replaced by with.
func splice(content []byte, start, end int64, with []byte) []byte {
	out := make([]byte, 0, int64(len(content))-(end-start)+int64(len(with)))
	out = append(out, content[:start]...)
	out = append(out, with...)
	return append(out, content[end:]...)
}
