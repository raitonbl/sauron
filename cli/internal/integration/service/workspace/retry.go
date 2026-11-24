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

	"github.com/delfimarime/sauron/cli/internal/app/config"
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

// jitterFactor spreads each delay by up to this share of itself either way, so callers that
// failed together do not retry together.
const jitterFactor = 0.2

// Retry runs op again while it fails with ErrRetryable, up to r.MaxAttempts tries (fewer than
// 1 is one), waiting r.Backoff before the second and doubling after each, give or take the
// jitter. Any other result, service.ErrNotFound included, is returned at once, as op gave
// it. A failure that used up the attempts reads "attempt N of M: <err>"; one that ends with
// ctx reads "<ctx err> after attempt N: <err>".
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

func attemptFailure(n, attempts int, err error) error {
	return fmt.Errorf("attempt %d of %d: %w", n, attempts, err)
}

// longestDelay is the last of the delays that start at backoff and double, saturating.
func longestDelay(backoff time.Duration, attempts int) time.Duration {
	for range attempts - 2 {
		if backoff > math.MaxInt64/2 {
			break
		}
		backoff *= 2
	}
	return backoff
}

func (w *Workspace) attempts(ctx context.Context, f *os.File, limit int64, fetch FetchFunc) error {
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
