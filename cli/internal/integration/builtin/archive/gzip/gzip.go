// Package gzip is the gzip archive format: a stream format compressed inside it, such as
// tar.gz, or else the one file it compresses.
package gzip

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
)

// headSize is how many first decompressed bytes the inner formats detect a stream on,
// as many as the engine gives a Format.
const headSize = 512

// fallbackName names the one entry of a gzip that records no name and whose file name
// does not end in .gz.
const fallbackName = "content"

var magic = []byte("\x1f\x8b")

// Format takes only stream formats inside it: a zip needs random access, which a gzip
// cannot give.
type Format struct {
	inner []archive.StreamFormat
}

// New is the gzip format holding the inner formats, detected in the order given.
func New(inner ...archive.StreamFormat) Format {
	return Format{inner: inner}
}

func (Format) Name() string { return "gzip" }

func (Format) Detect(head []byte) bool { return bytes.HasPrefix(head, magic) }

func (f Format) Open(r io.ReaderAt, size int64, limit int64) (archive.Reader, error) {
	zr, err := gzip.NewReader(io.NewSectionReader(r, 0, size))
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	// Limited here, not per entry: the inner format inflates bodies it skips, headers and
	// padding too.
	stream := bufio.NewReaderSize(archive.Limit(zr, limit), headSize)
	head, err := stream.Peek(headSize)
	if err != nil && !errors.Is(err, io.EOF) {
		_ = zr.Close()
		return nil, fmt.Errorf("%w", err)
	}
	for _, format := range f.inner {
		if !format.Detect(head) {
			continue
		}
		inner, err := format.OpenStream(stream)
		if err != nil {
			_ = zr.Close()
			return nil, fmt.Errorf("%w", err)
		}
		return closing{Reader: inner, zr: zr}, nil
	}
	entry := archive.Entry{Name: entryName(zr.Name, r), Size: declaredSize(r, size)}
	return single{entry: entry, content: stream, zr: zr}, nil
}

// entryName is the header's name, else the base name of the file r reads (an *os.File
// from the engine) without .gz.
func entryName(header string, r io.ReaderAt) string {
	if header != "" {
		return header
	}
	if named, ok := r.(interface{ Name() string }); ok {
		base := filepath.Base(named.Name())
		if name, ok := strings.CutSuffix(base, ".gz"); ok && name != "" {
			return name
		}
	}
	return fallbackName
}

// declaredSize is the trailer's size of the decompressed content, modulo 2^32 and of the
// last member only.
func declaredSize(r io.ReaderAt, size int64) int64 {
	var trailer [4]byte
	if _, err := r.ReadAt(trailer[:], size-4); err != nil {
		return 0
	}
	return int64(binary.LittleEndian.Uint32(trailer[:]))
}

// closing is an inner format's reader that also closes the decompressor under it.
type closing struct {
	archive.Reader
	zr *gzip.Reader
}

func (c closing) Close() error {
	return errors.Join(c.Reader.Close(), c.zr.Close())
}

// single is a gzip of one compressed file.
type single struct {
	entry   archive.Entry
	content io.Reader
	zr      *gzip.Reader
}

func (s single) Walk(fn func(e archive.Entry, content io.Reader) error) error {
	return fn(s.entry, s.content)
}

func (s single) Close() error {
	return s.zr.Close() //nolint:wrapcheck // closes nothing that can fail
}
