// Package manifest holds the editors of each ecosystem's manifest file: npm's
// package.json, Maven's pom.xml, Go's go.mod. Each Editor sets one version in one kind
// of manifest, changes only what it sets and keeps the rest of the file as it was, so
// the commit a scenario makes shows one line changed. A new ecosystem (Gradle,
// pyproject) is a new editor here.
package manifest

import "errors"

// ErrNoVersion is returned for a manifest that declares no version to replace.
var ErrNoVersion = errors.New("manifest: no version declared")

// ErrInvalid is returned for a manifest that cannot be read, or a version it cannot hold.
var ErrInvalid = errors.New("manifest: invalid manifest")

// Editor sets one version in one kind of manifest.
type Editor struct {
	// Name says what the editor sets, for error messages.
	Name string
	// Path is where the manifest sits when a sentence names no path.
	Path string
	// Edit returns content with the version set to version.
	Edit func(content []byte, version string) ([]byte, error)
}

// splice returns content with content[start:end] replaced by with, leaving content
// unchanged.
func splice(content []byte, start, end int64, with []byte) []byte {
	out := make([]byte, 0, int64(len(content))-(end-start)+int64(len(with)))
	out = append(out, content[:start]...)
	out = append(out, with...)
	return append(out, content[end:]...)
}
