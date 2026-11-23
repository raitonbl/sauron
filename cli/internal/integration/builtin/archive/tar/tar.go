// Package tar is the archive format of tar files, as written by every tar that uses the
// ustar or pax layout. A gzip around it is the gzip format's to open.
package tar

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"io/fs"

	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
)

const (
	magicOffset = 257
	magic       = "ustar"
)

type Format struct{}

func (Format) Name() string { return "tar" }

func (Format) Detect(head []byte) bool {
	return len(head) >= magicOffset+len(magic) &&
		bytes.HasPrefix(head[magicOffset:], []byte(magic))
}

func (f Format) Open(r io.ReaderAt, size int64) (archive.Reader, error) {
	return f.OpenStream(io.NewSectionReader(r, 0, size))
}

func (Format) OpenStream(r io.Reader) (archive.Reader, error) {
	return reader{r: tar.NewReader(r)}, nil
}

type reader struct {
	r *tar.Reader
}

func (t reader) Walk(fn func(e archive.Entry, content io.Reader) error) error {
	for {
		h, err := t.r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w", err)
		}
		// Metadata about the archive, not an entry of it.
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if err := fn(archive.Entry{Name: h.Name, Mode: mode(h), Size: h.Size}, t.r); err != nil {
			return err
		}
	}
}

func (reader) Close() error { return nil }

// mode maps the entry's type to fs.FileMode's type bits. What the engine has no
// word for, a hard link included, is fs.ModeIrregular, which it refuses.
func mode(h *tar.Header) fs.FileMode {
	perm := fs.FileMode(h.Mode).Perm() //nolint:gosec // permission bits only
	switch h.Typeflag {
	case tar.TypeReg, tar.TypeCont:
		return perm
	case tar.TypeDir:
		return fs.ModeDir | perm
	case tar.TypeSymlink:
		return fs.ModeSymlink | perm
	case tar.TypeChar:
		return fs.ModeDevice | fs.ModeCharDevice | perm
	case tar.TypeBlock:
		return fs.ModeDevice | perm
	case tar.TypeFifo:
		return fs.ModeNamedPipe | perm
	default:
		return fs.ModeIrregular | perm
	}
}
