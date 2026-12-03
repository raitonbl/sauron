package codecs

import (
	"context"
	"io"
)

type Codec interface {
	// How an unsupported archive's error names it.
	Name() string
	// Cut, dot included, from the file's name to name its one entry.
	Extension() string
	Detect(ctx context.Context, head []byte) bool
	NewReader(r io.Reader) (io.ReadCloser, error)
}
