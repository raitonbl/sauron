package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

var ErrRetryable = errors.New("workspace: retryable")

// Retryable marks err as one another attempt may not meet: a transport error, a stalled
// connection, a truncated body, an HTTP 5xx or 429. Its message stays err's.
func Retryable(err error) error {
	if err == nil {
		return nil
	}
	return retryable{err}
}

// StatusError classifies err, the failure of an answer with status code: a 404 wraps
// service.ErrNotFound, a 429 or 5xx is Retryable, any other is err.
func StatusError(code int, err error) error {
	switch {
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: %w", err, service.ErrNotFound)
	case code == http.StatusTooManyRequests, code >= http.StatusInternalServerError:
		return Retryable(err)
	}
	return err
}

// RetryableReads marks the errors of reading r, a connection cut short, as Retryable; what
// a copy fails to write stays unmarked.
func RetryableReads(r io.Reader) io.Reader { return retryableReads{r} }

type retryable struct{ err error }

func (r retryable) Error() string        { return r.err.Error() }
func (r retryable) Unwrap() error        { return r.err }
func (r retryable) Is(target error) bool { return target == ErrRetryable }

type retryableReads struct{ r io.Reader }

func (b retryableReads) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = Retryable(err)
	}
	return n, err
}

func (w *Workspace) attempts(ctx context.Context, f *os.File, limit int64, fetch FetchFunc) error {
	attempts := max(w.opts.MaxAttempts, 1)
	delay := w.opts.Backoff
	for attempt := 1; ; attempt++ {
		err := w.attempt(ctx, f, limit, fetch)
		if err == nil {
			return nil
		}
		if attempt == attempts || !errors.Is(err, ErrRetryable) {
			return fmt.Errorf("attempt %d of %d: %w", attempt, attempts, err)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w after attempt %d: %w", ctx.Err(), attempt, err)
		case <-timer.C:
		}
		delay *= 2
	}
}
