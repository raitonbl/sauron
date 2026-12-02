// Package zip is the archive format of the zip family: zip, jar, war, ear, apk and the like.
package zip

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/archive"
)

// The first bytes of an archive: a first entry's local header, or the end of an archive with no
// entry.
var magics = [][]byte{[]byte("PK\x03\x04"), []byte("PK\x05\x06")}

type Format struct{}

func (Format) Name() string { return "zip" }

func (Format) Detect(_ context.Context, head []byte) bool {
	for _, m := range magics {
		if bytes.HasPrefix(head, m) {
			return true
		}
	}
	return false
}

// Finds the central directory from the end, so a zip behind a prefix, such as an executable jar or
// a self-extracting zip, is read too.
func (Format) DetectFile(_ context.Context, r io.ReaderAt, size int64) bool {
	_, err := newReader(r, size)
	return err == nil
}

func (Format) Open(_ context.Context, r io.ReaderAt, size int64, _ *archive.Budget) (archive.Reader, error) {
	zr, err := newReader(r, size)
	if err != nil {
		return nil, err
	}
	return reader{zr}, nil
}

func newReader(r io.ReaderAt, size int64) (*zip.Reader, error) {
	zr, err := zip.NewReader(r, size)
	// The engine checks the entries' names, whatever GODEBUG=zipinsecurepath says.
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err //nolint:wrapcheck // open names the archive
	}
	return zr, nil
}

type reader struct {
	r *zip.Reader
}

func (z reader) Walk(fn func(e archive.Entry, content io.Reader) error) error {
	for _, f := range z.r.File {
		if err := z.visit(f, fn); err != nil {
			return err
		}
	}
	return nil
}

func (reader) Close() error { return nil }

func (z reader) visit(f *zip.File, fn func(e archive.Entry, content io.Reader) error) error {
	content := &lazyEntryContent{f: f}
	defer content.close()
	return fn(archive.Entry{Name: f.Name, Mode: f.Mode()}, content)
}

// Opened on the first read, so an entry the engine does not read is never decompressed.
type lazyEntryContent struct {
	f  *zip.File
	rc io.ReadCloser
}

func (l *lazyEntryContent) Read(p []byte) (int, error) {
	if l.rc == nil {
		rc, err := l.f.Open()
		if err != nil {
			return 0, err //nolint:wrapcheck // open names the archive
		}
		l.rc = rc
	}
	return l.rc.Read(p) //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}

func (l *lazyEntryContent) close() {
	if l.rc != nil {
		_ = l.rc.Close()
	}
}
