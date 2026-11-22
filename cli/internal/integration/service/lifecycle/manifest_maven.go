package lifecycle

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
)

// MavenVersionEditor sets the project version of a pom.xml.
var MavenVersionEditor = ManifestEditor{Name: "maven project version", Path: "pom.xml", Edit: mavenVersion}

// mavenVersion sets the <version> that is a direct child of <project>, never the one
// of <parent> or of a dependency.
func mavenVersion(content []byte, version string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(content))
	var path []string
	for {
		t, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%w: pom.xml has no project version; it may inherit its parent's", ErrNoManifestVersion)
		}
		if err != nil {
			return nil, fmt.Errorf("%w: pom.xml: %w", ErrInvalidManifest, err)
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
		return nil, fmt.Errorf("%w: pom.xml: %w", ErrInvalidManifest, err)
	} else if _, ok := t.(xml.CharData); !ok {
		return nil, fmt.Errorf("%w: the project version of pom.xml is empty", ErrNoManifestVersion)
	}
	end := dec.InputOffset()
	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(version)); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	return splice(content, start, end, escaped.Bytes()), nil
}
