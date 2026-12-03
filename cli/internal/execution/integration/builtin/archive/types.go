package archive

import (
	"context"
	"io"
)

type Reader interface {
	// Calls fn once per entry, in the archive's order. content can be read only during fn's own
	// call.
	Walk(fn func(e Entry, content io.Reader) error) error
	Close() error
}

type Format interface {
	Name() string
	Detect(ctx context.Context, head []byte) bool
	// A format that inflates reads through LimitInflated(ctx, stream, budget), so an operation never inflates past
	// its budget nor goes on once ctx is done. The engine bounds its own reads of the entries.
	Open(ctx context.Context, r io.ReaderAt, size int64, budget *Budget) (Reader, error)
}

// What it inflates of r draws on the budget, as in Open.
type StreamFormat interface {
	Format
	OpenStream(ctx context.Context, r io.Reader, budget *Budget) (Reader, error)
}
