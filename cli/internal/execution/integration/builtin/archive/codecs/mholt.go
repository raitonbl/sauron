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
	// The zstd CLI's own decoding limit: every level's window fits, only --long's may not.
	zstdWindowMax = 128 << 20
	// The dictionary cap the library opens the xz decoder with, xz -9's dictionary.
	xzDictMax = fastxz.DefaultDictMax
	// Bounds both what brotli's DetectFile reads of a file and what it inflates.
	probeSize = 64 << 10
)

// In detection order. zstd and xz refuse a stream declaring a window over a fixed cap before allocating
// it, so what a decoder holds never depends on the stream. Brotli has no magic number, so the library
// guesses it from a trial decompression: it goes last. Zlib is left out: its two-byte header is too weak
// a sign. Lzip is left out: the library's reader panics on a short file and reads the whole file into
// memory before inflating any of it.
func MholtCodecs() []Codec {
	return []Codec{
		mholtCodec{compression: mholt.Zstd{DecoderOptions: zstdOptions()}, errWindowTooLarge: zstd.ErrWindowSizeExceeded, windowMax: zstdWindowMax},
		mholtCodec{compression: mholt.Xz{}, errWindowTooLarge: fastxz.ErrMemlimit, windowMax: xzDictMax},
		mholtCodec{compression: mholt.Bz2{}},
		mholtCodec{compression: mholt.Lz4{}},
		mholtCodec{compression: mholt.Sz{}},
		mholtCodec{compression: mholt.MinLZ{}},
		brotli{mholtCodec{compression: mholt.Brotli{}}},
	}
}

type mholtCodec struct {
	compression mholt.Compression
	// nil for a decoder without a window cap.
	errWindowTooLarge error
	windowMax         int64
}

func (c mholtCodec) Name() string { return strings.TrimPrefix(c.compression.Extension(), ".") }

func (c mholtCodec) Extension() string { return c.compression.Extension() }

func (c mholtCodec) Detect(ctx context.Context, head []byte) bool {
	mr, err := c.compression.Match(ctx, "", bytes.NewReader(head))
	return err == nil && mr.ByStream
}

func (c mholtCodec) NewReader(r io.Reader) (io.ReadCloser, error) {
	rc, err := c.compression.OpenReader(r)
	if err != nil {
		return nil, c.explainWindowLimit(err)
	}
	if c.errWindowTooLarge == nil {
		return rc, nil
	}
	return windowCheckedReader{ReadCloser: rc, c: c}, nil
}

func (c mholtCodec) explainWindowLimit(err error) error {
	if c.errWindowTooLarge != nil && errors.Is(err, c.errWindowTooLarge) {
		return fmt.Errorf("%w: the stream needs a window over the %d MiB the decoder allows", err, c.windowMax>>20)
	}
	return err
}

type windowCheckedReader struct {
	io.ReadCloser
	c mholtCodec
}

func (w windowCheckedReader) Read(p []byte) (int, error) {
	n, err := w.ReadCloser.Read(p)
	if err != nil && errors.Is(err, w.c.errWindowTooLarge) {
		return n, w.c.explainWindowLimit(err)
	}
	return n, err //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}

// Also recognises a whole file: the library's guess refuses a head that does not inflate to 1KiB, as
// an incompressible content's does not.
type brotli struct {
	mholtCodec
}

// Accepts a file whose first probeSize bytes inflate, to at most probeSize bytes, without a
// decoding error. Running out of those bytes, or of the file, refuses nothing: a truncated stream
// is a brotli all the same, and fails when it is read.
func (b brotli) DetectFile(_ context.Context, file io.Reader) bool {
	rc, err := b.compression.OpenReader(io.LimitReader(file, probeSize))
	if err != nil {
		return false
	}
	defer func() { _ = rc.Close() }()
	_, err = io.CopyN(io.Discard, rc, probeSize)
	return err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}

func zstdOptions() []zstd.DOption {
	return []zstd.DOption{
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderLowmem(true),
		zstd.WithDecoderMaxWindow(zstdWindowMax),
	}
}
