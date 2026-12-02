// Package codecs composes a compression with the stream formats it may hold: a tar.gz is New(Gzip{}, tar.Format{}).
package codecs

import (
	"bufio"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/archive"
)

const fallbackEntryName = "content"

type Codec interface {
	// How an unsupported archive's error names it.
	Name() string
	// Cut, dot included, from the file's name to name its one entry.
	Extension() string
	Detect(ctx context.Context, head []byte) bool
	NewReader(r io.Reader) (io.ReadCloser, error)
}

// A Codec whose head alone may not show its stream, as brotli's, which has no magic number.
type fileDetector interface {
	// Whether file, a whole file named with the codec's extension whose head Detect refused, is
	// compressed with it.
	DetectFile(ctx context.Context, file io.Reader) bool
}

type entryNamer interface {
	// head is the compressed stream's first bytes; "" when it records no name.
	EntryName(head []byte) string
}

// Takes only stream formats inside it: a zip needs random access, which a compressed stream cannot
// give.
type Format struct {
	codec Codec
	inner []archive.StreamFormat
}

// inner formats are tried in the order given.
func New(codec Codec, inner ...archive.StreamFormat) Format {
	return Format{codec: codec, inner: inner}
}

func (f Format) Name() string { return f.codec.Name() }

func (f Format) Detect(ctx context.Context, head []byte) bool { return f.codec.Detect(ctx, head) }

func (f Format) DetectFile(ctx context.Context, r io.ReaderAt, size int64) bool {
	d, ok := f.codec.(fileDetector)
	if !ok || !strings.HasSuffix(strings.ToLower(f.fileName(r)), f.codec.Extension()) {
		return false
	}
	return d.DetectFile(ctx, io.NewSectionReader(r, 0, size))
}

func (f Format) Open(ctx context.Context, r io.ReaderAt, size int64, budget *archive.Budget) (archive.Reader, error) {
	return f.open(ctx, io.NewSectionReader(r, 0, size), f.fileName(r), budget)
}

func (f Format) OpenStream(ctx context.Context, r io.Reader, budget *archive.Budget) (archive.Reader, error) {
	return f.open(ctx, r, "", budget)
}

// What it inflates goes to the first inner format accepting its head, else is held as one entry.
func (f Format) open(ctx context.Context, r io.Reader, file string, budget *archive.Budget) (archive.Reader, error) {
	compressed := bufio.NewReaderSize(r, archive.HeadSize)
	head, err := f.peek(compressed)
	if err != nil {
		return nil, err
	}
	rc, err := f.codec.NewReader(compressed)
	if err != nil {
		return nil, err
	}
	// Limited here, not per entry: the inner format inflates bodies it skips, headers and
	// padding too, and ctx stops those skips as well.
	inflated := bufio.NewReaderSize(&stickyErrorReader{r: archive.LimitInflated(ctx, rc, budget)}, archive.HeadSize)
	inner, err := f.peek(inflated)
	if err != nil {
		_ = rc.Close()
		return nil, err
	}
	for _, format := range f.inner {
		if !format.Detect(ctx, inner) {
			continue
		}
		reader, err := format.OpenStream(ctx, inflated, budget)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		return decompressorClosingReader{Reader: reader, decompressor: rc}, nil
	}
	return singleEntryReader{entry: archive.Entry{Name: f.entryName(head, file)}, content: inflated, decompressor: rc}, nil
}

func (f Format) peek(r *bufio.Reader) ([]byte, error) {
	head, err := r.Peek(archive.HeadSize)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err //nolint:wrapcheck // open names the archive
	}
	return head, nil
}

// Name of the file r reads when it is an *os.File from the engine, else "".
func (f Format) fileName(r io.ReaderAt) string {
	if named, ok := r.(interface{ Name() string }); ok {
		return named.Name()
	}
	return ""
}

func (f Format) entryName(head []byte, file string) string {
	if n, ok := f.codec.(entryNamer); ok {
		if name := n.EntryName(head); name != "" {
			return name
		}
	}
	if name, ok := strings.CutSuffix(filepath.Base(file), f.codec.Extension()); ok && name != "" {
		return name
	}
	return fallbackEntryName
}

// Keeps the first error of r: some decompressors, lz4's among them, fail when read again after
// io.EOF, as bufio does. It also hides r's io.WriterTo, which would read past that io.EOF.
type stickyErrorReader struct {
	r   io.Reader
	err error
}

func (s *stickyErrorReader) Read(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	n, err := s.r.Read(p)
	s.err = err
	return n, err //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}

type decompressorClosingReader struct {
	archive.Reader
	decompressor io.Closer
}

func (c decompressorClosingReader) Close() error {
	return errors.Join(c.Reader.Close(), c.decompressor.Close())
}

type singleEntryReader struct {
	entry        archive.Entry
	content      io.Reader
	decompressor io.Closer
}

func (s singleEntryReader) Walk(fn func(e archive.Entry, content io.Reader) error) error {
	return fn(s.entry, s.content)
}

func (s singleEntryReader) Close() error {
	return s.decompressor.Close() //nolint:wrapcheck // a decompressor's close
}
