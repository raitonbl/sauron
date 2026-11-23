// Package tar is the archive format of tar files: v7, ustar, pax and GNU, and the only
// tar reader. A compression around it is builtin/archive/codecs' to open.
package tar

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
)

const (
	blockSize      = 512
	magicOffset    = 257
	magic          = "ustar"
	checksumOffset = 148
	checksumSize   = 8
)

type Format struct{}

func (Format) Name() string { return "tar" }

// Detect accepts a ustar or GNU magic, else a first block that is a v7 header, known by
// its checksum, or all zeros, which is an empty tar.
func (Format) Detect(_ context.Context, head []byte) bool {
	if len(head) >= magicOffset+len(magic) && bytes.HasPrefix(head[magicOffset:], []byte(magic)) {
		return true
	}
	if len(head) < blockSize {
		return false
	}
	block := head[:blockSize]
	return bytes.Equal(block, make([]byte, blockSize)) || validChecksum(block)
}

// validChecksum is whether the header's checksum field matches its bytes, summed as
// unsigned or as signed bytes, as archive/tar accepts either.
func validChecksum(block []byte) bool {
	field := strings.Trim(string(block[checksumOffset:checksumOffset+checksumSize]), " \x00")
	want, err := strconv.ParseInt(field, 8, 64)
	if err != nil {
		return false
	}
	var unsigned, signed int64
	for i, c := range block {
		if i >= checksumOffset && i < checksumOffset+checksumSize {
			c = ' '
		}
		unsigned += int64(c)
		signed += int64(c)
		if c >= 0x80 {
			signed -= 0x100
		}
	}
	return want == unsigned || want == signed
}

func (f Format) Open(ctx context.Context, r io.ReaderAt, size int64, budget *archive.Budget) (archive.Reader, error) {
	return f.OpenStream(ctx, io.NewSectionReader(r, 0, size), budget)
}

// OpenStream inflates nothing, so it leaves the budget to the engine's reads.
func (Format) OpenStream(_ context.Context, r io.Reader, _ *archive.Budget) (archive.Reader, error) {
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
		e := archive.Entry{Name: h.Name, Mode: mode(h), Size: h.Size, Meta: h.Typeflag == tar.TypeXGlobalHeader}
		if err := fn(e, t.r); err != nil {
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
	case tar.TypeReg, tar.TypeCont, tar.TypeGNUSparse:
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
