package codecs

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
)

var magic = []byte("\x1f\x8b")

// Gzip is gzip, read with the standard library.
type Gzip struct{}

func (Gzip) Name() string { return "gz" }

func (Gzip) Extension() string { return ".gz" }

func (Gzip) Detect(_ context.Context, head []byte) bool { return bytes.HasPrefix(head, magic) }

func (Gzip) NewReader(r io.Reader) (io.ReadCloser, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return zr, nil
}

// EntryName is the name the header records, "" for none or for a header longer than
// head.
func (Gzip) EntryName(head []byte) string {
	zr, err := gzip.NewReader(bytes.NewReader(head))
	if err != nil {
		return ""
	}
	return zr.Name
}
