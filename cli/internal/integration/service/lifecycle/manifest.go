package lifecycle

import "errors"

// ErrNoManifestVersion is returned for a manifest that declares no version to replace.
var ErrNoManifestVersion = errors.New("lifecycle: no version declared in the manifest")

// ErrInvalidManifest is returned for a manifest that cannot be read, or a version it cannot hold.
var ErrInvalidManifest = errors.New("lifecycle: invalid manifest")

// ManifestEditor sets one version in one kind of manifest.
type ManifestEditor struct {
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
