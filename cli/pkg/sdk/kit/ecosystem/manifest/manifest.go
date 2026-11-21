// Package manifest is the contract of the manifest editors of kit/ecosystem (npm,
// java, golang): each sets one version in one kind of manifest, changes only what it
// sets and keeps the rest of the file as it was, so the commit a scenario makes shows
// one line changed.
package manifest

import "errors"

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

// Splice returns content with content[start:end] replaced by with, leaving content
// unchanged.
func Splice(content []byte, start, end int64, with []byte) []byte {
	out := make([]byte, 0, int64(len(content))-(end-start)+int64(len(with)))
	out = append(out, content[:start]...)
	out = append(out, with...)
	return append(out, content[end:]...)
}
