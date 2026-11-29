package event

import "context"

// Pipe runs stage on every value of in, in order, in one goroutine, and sends the results
// it keeps (stage returns true) on the returned unbuffered channel. The channel closes when
// in closes or ctx ends, so a reader that stops cancels ctx to free the goroutine.
func Pipe[A, B any](ctx context.Context, in <-chan A, stage func(A) (B, bool)) <-chan B {
	out := make(chan B)
	go func() {
		defer close(out)
		for {
			var a A
			select {
			case <-ctx.Done():
				return
			case v, ok := <-in:
				if !ok {
					return
				}
				a = v
			}
			b, keep := stage(a)
			if !keep {
				continue
			}
			select {
			case out <- b:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}
