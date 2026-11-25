package archive

import (
	"context"
	"io"
)

// Budget is the bytes one operation may still extract, shared by every walk it makes.
// A nil Budget is no limit.
type Budget struct {
	// inflated is what formats may still inflate through Limit.
	inflated int64
	// read is what the engine may still read of the entries. It is counted apart from
	// inflated: most of these bytes were inflated already, but a format can also make up
	// bytes it never inflates, as a tar's sparse holes.
	read int64
}

// NewBudget is a budget of n bytes; n of zero or less is no limit.
func NewBudget(n int64) *Budget {
	if n <= 0 {
		return nil
	}
	return &Budget{inflated: n, read: n}
}

func (b *Budget) left() int64 {
	if b == nil {
		return 0
	}
	return b.inflated
}

func (b *Budget) charge(inflated int64) {
	if b != nil {
		b.inflated -= inflated
	}
}

// Limit is r drawing on the budget, failing once it is spent or ctx is done, so a
// cancelled step also stops what a format inflates and skips.
func Limit(ctx context.Context, r io.Reader, b *Budget) io.Reader {
	r = &live{ctx: ctx, r: r}
	if b == nil {
		return r
	}
	return &capped{r: r, left: &b.inflated}
}

type live struct {
	ctx context.Context
	r   io.Reader
}

func (l *live) Read(p []byte) (int, error) {
	if err := l.ctx.Err(); err != nil {
		return 0, err //nolint:wrapcheck // open names the archive
	}
	return l.r.Read(p) //nolint:wrapcheck // io.Copy relies on io.EOF unwrapped
}

// capped fails once more than left bytes are read, so the limit holds whatever the
// header declares.
type capped struct {
	r    io.Reader
	left *int64
}

func (c *capped) Read(p []byte) (int, error) {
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
