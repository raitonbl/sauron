package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var ErrRetryable = errors.New("workspace: retryable")

// Marks err as one another attempt may not meet: a transport error, a stalled connection, a
// truncated body, an HTTP 5xx or 429. Its message stays err's.
func Retryable(err error) error {
	if err == nil {
		return nil
	}
	return retryable{err}
}

func ClassifyStatus(code int, err error) error {
	switch {
	case code == http.StatusNotFound:
		return fmt.Errorf("%w: %w", err, service.ErrNotFound)
	case code == http.StatusTooManyRequests, code >= http.StatusInternalServerError:
		return Retryable(err)
	}
	return err
}

// Marks the errors of reading r, a connection cut short, as Retryable; what a copy fails to write
// stays unmarked.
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

// Each delay is spread by up to this share of itself either way, so callers that failed together do
// not retry together.
const jitterFactor = 0.2

// Only ErrRetryable is retried: any other result, service.ErrNotFound included, is returned
// at once, as op gave it. Fewer than 1 attempt is one; the wait starts at r.Backoff and
// doubles. A failure reads "attempt N of M: <err>", or "<ctx err> after attempt N: <err>"
// when ctx ended it.
func Retry[T any](ctx context.Context, r config.Retry, op func(context.Context) (T, error)) (T, error) {
	attempts := max(r.MaxAttempts, 1)
	policy := retrypolicy.NewBuilder[T]().
		WithMaxAttempts(attempts).
		WithBackoff(r.Backoff, longestDelay(r.Backoff, attempts)).
		WithJitterFactor(jitterFactor).
		HandleErrors(ErrRetryable).
		ReturnLastFailure().
		Build()
	var (
		n    int
		last error
		got  T
	)
	v, err := failsafe.With(policy).WithContext(ctx).Get(func() (T, error) {
		n++
		got, last = op(ctx)
		return got, last
	})
	switch {
	case last == nil:
		return got, nil // failsafe reports a context that ended during the attempt as a failure
	case !errors.Is(err, last):
		return v, fmt.Errorf("%w after attempt %d: %w", err, n, last)
	case !errors.Is(err, ErrRetryable):
		return v, last
	}
	return v, attemptFailure(n, attempts, err)
}

func (w *Workspace) fetchWithRetries(ctx context.Context, f *os.File, limit int64, fetch FetchFunc) error {
	attempts, n := max(w.opts.MaxAttempts, 1), 0
	_, err := Retry(ctx, w.opts.Retry, func(ctx context.Context) (struct{}, error) {
		n++
		err := w.attempt(ctx, f, limit, fetch)
		if err != nil && !errors.Is(err, ErrRetryable) {
			err = attemptFailure(n, attempts, err) // Retry returns it as it is, and the fetch's failure names the attempt
		}
		return struct{}{}, err
	})
	return err
}

func attemptFailure(n, attempts int, err error) error {
	return fmt.Errorf("attempt %d of %d: %w", n, attempts, err)
}

// It saturates instead of overflowing.
func longestDelay(backoff time.Duration, attempts int) time.Duration {
	for range attempts - 2 {
		if backoff > math.MaxInt64/2 {
			break
		}
		backoff *= 2
	}
	return backoff
}
