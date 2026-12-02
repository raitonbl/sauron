package lifecycle

import (
	"errors"
	"path"
)

var errNoManifestVersion = errors.New("no version declared in the manifest")

var errInvalidManifest = errors.New("invalid manifest")

type manifestEditor struct {
	Name string
	Path string
	Edit func(content []byte, version string) ([]byte, error)
	// Editors of the files that repeat the version, such as a lockfile: each Path is relative to
	// the manifest's folder, and a companion is edited only when its file exists.
	Companions []manifestEditor
}

func (w *Worktree) siblingPath(p, name string) string {
	return path.Join(path.Dir(p), name)
}

// Leaves content unchanged.
func splice(content []byte, start, end int64, with []byte) []byte {
	out := make([]byte, 0, int64(len(content))-(end-start)+int64(len(with)))
	out = append(out, content[:start]...)
	out = append(out, with...)
	return append(out, content[end:]...)
}
