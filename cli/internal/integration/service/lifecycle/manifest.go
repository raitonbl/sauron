package lifecycle

import (
	"errors"
	"path"
)

var errNoManifestVersion = errors.New("lifecycle: no version declared in the manifest")

var errInvalidManifest = errors.New("lifecycle: invalid manifest")

type manifestEditor struct {
	Name string
	Path string
	Edit func(content []byte, version string) ([]byte, error)
	// Companions are the editors of the files that repeat the version, such as a
	// lockfile. Each Path is relative to the folder of the manifest, and a companion
	// is edited, in the same commit, only when its file exists.
	Companions []manifestEditor
}

// splice leaves content unchanged.
func splice(content []byte, start, end int64, with []byte) []byte {
	out := make([]byte, 0, int64(len(content))-(end-start)+int64(len(with)))
	out = append(out, content[:start]...)
	out = append(out, with...)
	return append(out, content[end:]...)
}

func beside(p, name string) string {
	return path.Join(path.Dir(p), name)
}
