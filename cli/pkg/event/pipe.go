package event

import "context"

// Pipe runs stage on every value of in, in order, in one task of the submitter, and sends the
// results it keeps (stage returns true) on the returned unbuffered channel. The channel closes when
// in closes or ctx ends, so a reader that stops cancels ctx to free the task. A refused task
// starts nothing and leaves in untouched.
func Pipe[A, B any](ctx context.Context, submit func(task func()) error, in <-chan A, stage func(A) (B, bool)) (<-chan B, error) {
	out := make(chan B)
	if err := submit(func() {
		defer close(out)
		runStage(ctx, in, out, stage)
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// runStage is Pipe's task: it returns when in closes or ctx ends.
func runStage[A, B any](ctx context.Context, in <-chan A, out chan<- B, stage func(A) (B, bool)) {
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
}
