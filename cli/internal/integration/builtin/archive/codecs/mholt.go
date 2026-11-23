package codecs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/klauspost/compress/zstd"
	mholt "github.com/mholt/archives"
	fastxz "github.com/mikelolasagasti/xz"

)

const (
	// zstdWindowMax is the zstd CLI's own decoding limit: every level's window fits, only
	// --long's may not.
	zstdWindowMax = 128 << 20
	// xzDictMax is the dictionary cap the library opens the xz decoder with, xz -9's
	// dictionary.
	xzDictMax = fastxz.DefaultDictMax
	// probeSize bounds both what brotli's DetectFile reads of a file and what it inflates.
	probeSize = 64 << 10
)

// Codecs are the library's compressions, in the order they are detected. zstd and xz
// refuse a stream declaring a window over a fixed cap before allocating it, so what a
// decoder holds never depends on the stream. Brotli has no magic number, so the library
// guesses it from a trial decompression: it goes last. Gzip is the standard library's
// (Gzip). Zlib is left out: its two-byte header is too weak a sign. Lzip is left out:
// the library's reader panics on a short file and reads the whole file into memory
// before inflating any of it.
func Library() []Codec {
	return []Codec{
		library{c: mholt.Zstd{DecoderOptions: zstdOptions()}, tooLarge: zstd.ErrWindowSizeExceeded, windowMax: zstdWindowMax},
		library{c: mholt.Xz{}, tooLarge: fastxz.ErrMemlimit, windowMax: xzDictMax},
		library{c: mholt.Bz2{}},
		library{c: mholt.Lz4{}},
		library{c: mholt.Sz{}},
		library{c: mholt.MinLZ{}},
		brotli{library{c: mholt.Brotli{}}},
	}
}

// zstdOptions decode on the caller's goroutine, with buffers grown as needed rather
// than sized up front.
func zstdOptions() []zstd.DOption {
	return []zstd.DOption{
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderLowmem(true),
		zstd.WithDecoderMaxWindow(zstdWindowMax),
	}
}

// library is a compression of the library.
type library struct {
	c mholt.Compression
	// tooLarge is the decoder's error for a window over windowMax bytes, nil for a
	// decoder without one.
	tooLarge  error
	windowMax int64
}

func (c library) Name() string { return strings.TrimPrefix(c.c.Extension(), ".") }

func (c library) Extension() string { return c.c.Extension() }

func (c library) Detect(ctx context.Context, head []byte) bool {
	mr, err := c.c.Match(ctx, "", bytes.NewReader(head))
	return err == nil && mr.ByStream
}

func (c library) NewReader(r io.Reader) (io.ReadCloser, error) {
	rc, err := c.c.OpenReader(r)
	if err != nil {
		return nil, c.wrap(err)
	}
	if c.tooLarge == nil {
		return rc, nil
	}
	return windowed{ReadCloser: rc, c: c}, nil
}

// wrap names the window cap when err is the decoder refusing a window over it.
func (c library) wrap(err error) error {
	if c.tooLarge != nil && errors.Is(err, c.tooLarge) {
		return fmt.Errorf("%w: the stream needs a window over the %d MiB the decoder allows", err, c.windowMax>>20)
	}
	return fmt.Errorf("%w", err)
}

// windowed is a decoder whose window error names its cap.
type windowed struct {
	io.ReadCloser
	c library
}

func (w windowed) Read(p []byte) (int, error) {
	n, err := w.ReadCloser.Read(p)
	if err != nil && errors.Is(err, w.c.tooLarge) {
		return n, w.c.wrap(err)
	}
	return n, err //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}

// brotli is the library's brotli, which also recognises a whole file: the library's
// guess refuses a head that does not inflate to 1KiB, as an incompressible content's
// does not.
type brotli struct {
	library
}

// DetectFile accepts a file whose first probeSize bytes inflate, to at most probeSize
// bytes, without a decoding error. Running out of those bytes, or of the file, refuses
// nothing: a truncated stream is a brotli all the same, and fails when it is read.
func (b brotli) DetectFile(_ context.Context, file io.Reader) bool {
	rc, err := b.c.OpenReader(io.LimitReader(file, probeSize))
	if err != nil {
		return false
	}
	defer func() { _ = rc.Close() }()
	_, err = io.CopyN(io.Discard, rc, probeSize)
	return err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
