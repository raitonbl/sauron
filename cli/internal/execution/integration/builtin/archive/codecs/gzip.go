package codecs

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
)

var gzipMagic = []byte("\x1f\x8b")

type Gzip struct{}

func (Gzip) Name() string { return "gz" }

func (Gzip) Extension() string { return ".gz" }

func (Gzip) Detect(_ context.Context, head []byte) bool { return bytes.HasPrefix(head, gzipMagic) }

func (Gzip) NewReader(r io.Reader) (io.ReadCloser, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err //nolint:wrapcheck // open names the archive
	}
	return zr, nil
}

// "" also for a header longer than head.
func (Gzip) EntryName(head []byte) string {
	zr, err := gzip.NewReader(bytes.NewReader(head))
	if err != nil {
		return ""
	}
	return zr.Name
}
