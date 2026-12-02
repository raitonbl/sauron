package archive

import (
	"context"
	"io"
)

// The bytes one operation may still extract, shared by every walk it makes. A nil Budget is no
// limit.
type Budget struct {
	leftToInflate int64
	// What the engine may still read of the entries. It is counted apart from leftToInflate: most
	// of these bytes were inflated already, but a format can also make up bytes it never inflates,
	// as a tar's sparse holes.
	leftToRead int64
}

// n <= 0 is no limit.
func NewBudget(n int64) *Budget {
	if n <= 0 {
		return nil
	}
	return &Budget{leftToInflate: n, leftToRead: n}
}

func (b *Budget) left() int64 {
	if b == nil {
		return 0
	}
	return b.leftToInflate
}

func (b *Budget) charge(inflated int64) {
	if b != nil {
		b.leftToInflate -= inflated
	}
}

// Returns r drawing on the budget, failing once it is spent or ctx is done, so a cancelled step
// also stops what a format inflates and skips.
func LimitInflated(ctx context.Context, r io.Reader, b *Budget) io.Reader {
	r = &contextReader{ctx: ctx, r: r}
	if b == nil {
		return r
	}
	return &budgetReader{r: r, left: &b.leftToInflate}
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (l *contextReader) Read(p []byte) (int, error) {
	if err := l.ctx.Err(); err != nil {
		return 0, err //nolint:wrapcheck // open names the archive
	}
	return l.r.Read(p) //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}

// Fails once more than left bytes are read, so the limit holds whatever the header declares.
type budgetReader struct {
	r    io.Reader
	left *int64
}

func (c *budgetReader) Read(p []byte) (int, error) {
	if int64(len(p)) > *c.left+1 {
		p = p[:*c.left+1]
	}
	n, err := c.r.Read(p)
	if int64(n) > *c.left {
		*c.left = 0
		return 0, errTooLarge
	}
	*c.left -= int64(n)
	return n, err //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}
