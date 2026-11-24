package workspace

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

func TestRetryable(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "an error", err: errBoom, wantErr: ErrRetryable},
		{name: "no error", err: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.err

			// Act
			got := Retryable(err)

			// Assert
			require.ErrorIs(t, got, tt.wantErr)
			if tt.wantErr != nil {
				assert.ErrorIs(t, got, errBoom)
				assert.EqualError(t, got, errBoom.Error(), "the message stays the error's")
			}
		})
	}
}

func TestStatusError(t *testing.T) {
	tests := []struct {
		code          int
		wantNotFound  bool
		wantRetryable bool
		wantMsg       string
	}{
		{code: http.StatusNotFound, wantNotFound: true, wantMsg: "boom: service: not found"},
		{code: http.StatusUnauthorized, wantMsg: "boom"},
		{code: http.StatusForbidden, wantMsg: "boom"},
		{code: http.StatusGone, wantMsg: "boom"},
		{code: http.StatusTooManyRequests, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusInternalServerError, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusBadGateway, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusServiceUnavailable, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusOK, wantMsg: "boom"},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.code), func(t *testing.T) {
			// Arrange
			err := errBoom

			// Act
			got := StatusError(tt.code, err)

			// Assert
			require.ErrorIs(t, got, errBoom)
			assert.EqualError(t, got, tt.wantMsg)
			assert.Equal(t, tt.wantNotFound, errors.Is(got, service.ErrNotFound))
			assert.Equal(t, tt.wantRetryable, errors.Is(got, ErrRetryable))
		})
	}
}

func TestRetryableReads(t *testing.T) {
	tests := []struct {
		name          string
		r             io.Reader
		wantContent   string
		wantErr       error
		wantRetryable bool
	}{
		{name: "the whole body", r: strings.NewReader("PK-app"), wantContent: "PK-app"},
		{
			name:        "a body cut short",
			r:           io.MultiReader(strings.NewReader("PK"), iotest.ErrReader(io.ErrUnexpectedEOF)),
			wantContent: "PK", wantErr: io.ErrUnexpectedEOF, wantRetryable: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var buf strings.Builder

			// Act
			_, err := io.Copy(&buf, RetryableReads(tt.r))

			// Assert
			assert.Equal(t, tt.wantContent, buf.String())
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantRetryable, errors.Is(err, ErrRetryable))
		})
	}
}

func TestRetry(t *testing.T) {
	transient := Retryable(errBoom)
	retry := config.Retry{MaxAttempts: 3, Backoff: time.Second}
	tests := []struct {
		name      string
		retry     config.Retry
		failures  []error
		wantCalls int
		wantValue string
		wantErr   error
		wantMsg   string
	}{
		{name: "success at once", retry: retry, wantCalls: 1, wantValue: "ok"},
		{name: "success on the second attempt", retry: retry, failures: []error{transient}, wantCalls: 2, wantValue: "ok"},
		{
			name: "every attempt failed", retry: retry, failures: []error{transient, transient, transient},
			wantCalls: 3, wantErr: ErrRetryable, wantMsg: "attempt 3 of 3: boom",
		},
		{
			name: "no attempts set is one attempt", failures: []error{transient},
			wantCalls: 1, wantErr: errBoom, wantMsg: "attempt 1 of 1: boom",
		},
		{
			name: "another failure is returned at once, as it is", retry: retry, failures: []error{errBoom},
			wantCalls: 1, wantErr: errBoom, wantMsg: "boom",
		},
		{
			name: "not found is never retried, nor prefixed", retry: retry, failures: []error{service.ErrNotFound},
			wantCalls: 1, wantErr: service.ErrNotFound, wantMsg: "service: not found",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				calls := 0

				// Act
				got, err := Retry(t.Context(), tt.retry, func(context.Context) (string, error) {
					calls++
					if calls <= len(tt.failures) {
						return "", tt.failures[calls-1]
					}
					return "ok", nil
				})

				// Assert
				assert.Equal(t, tt.wantCalls, calls)
				assert.Equal(t, tt.wantValue, got)
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
					assert.EqualError(t, err, tt.wantMsg)
					return
				}
				require.NoError(t, err)
			})
		})
	}
}

func TestRetryStopsWhenTheContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		calls := 0

		// Act
		_, err := Retry(ctx, config.Retry{MaxAttempts: 5, Backoff: time.Minute}, func(context.Context) (string, error) {
			calls++
			return "", Retryable(errBoom)
		})

		// Assert
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorIs(t, err, ErrRetryable)
		assert.EqualError(t, err, "context deadline exceeded after attempt 1: boom")
		assert.Equal(t, 1, calls)
	})
}

// delayBounds returns, for each wait before an attempt, the least and the most it may take:
// the backoff doubled once per earlier wait, give or take the jitter.
func delayBounds(backoff time.Duration, attempts int) [][2]time.Duration {
	var bounds [][2]time.Duration
	for k := range attempts - 1 {
		step := float64(backoff << k)
		bounds = append(bounds, [2]time.Duration{
			time.Duration(step * (1 - jitterFactor)),
			time.Duration(step * (1 + jitterFactor)),
		})
	}
	return bounds
}

func TestRetryKeepsASuccessTheContextEndedDuring(t *testing.T) {
	// Arrange
	ctx, cancel := context.WithCancel(t.Context())

	// Act
	got, err := Retry(ctx, config.Retry{MaxAttempts: 3, Backoff: time.Second}, func(context.Context) (string, error) {
		cancel()
		return "ok", nil
	})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "ok", got)
}

func TestRetryDelays(t *testing.T) {
	const (
		backoff  = time.Second
		attempts = 5
		rounds   = 50
	)
	bounds := delayBounds(backoff, attempts)
	for range rounds {
		synctest.Test(t, func(t *testing.T) {
			// Arrange
			start := time.Now()
			var at []time.Duration

			// Act
			_, err := Retry(t.Context(), config.Retry{MaxAttempts: attempts, Backoff: backoff}, func(context.Context) (string, error) {
				at = append(at, time.Since(start))
				return "", Retryable(errBoom)
			})

			// Assert
			require.ErrorIs(t, err, ErrRetryable)
			require.Len(t, at, attempts)
			for k, b := range bounds {
				delay := at[k+1] - at[k]
				assert.GreaterOrEqual(t, delay, b[0], "delay %d", k+1)
				assert.LessOrEqual(t, delay, b[1], "delay %d", k+1)
			}
		})
	}
}

func TestRetryReturnsAsItIsTheFailureThatEndedTheRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		calls := 0

		// Act
		_, err := Retry(t.Context(), config.Retry{MaxAttempts: 3, Backoff: time.Second}, func(context.Context) (string, error) {
			calls++
			if calls == 1 {
				return "", Retryable(errBoom)
			}
			return "", service.ErrNotFound
		})

		// Assert
		require.ErrorIs(t, err, service.ErrNotFound)
		assert.EqualError(t, err, "service: not found", "the failure that ended the retries is not one that was retried")
		assert.Equal(t, 2, calls)
	})
}

func TestLongestDelay(t *testing.T) {
	tests := []struct {
		name     string
		backoff  time.Duration
		attempts int
		want     time.Duration
	}{
		{name: "one attempt waits for nothing", backoff: time.Second, attempts: 1, want: time.Second},
		{name: "two attempts wait once", backoff: time.Second, attempts: 2, want: time.Second},
		{name: "doubles after each wait", backoff: time.Second, attempts: 5, want: 8 * time.Second},
		{name: "saturates instead of overflowing", backoff: 2 * time.Hour, attempts: 100, want: 2 * time.Hour << 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			backoff, attempts := tt.backoff, tt.attempts

			// Act
			got := longestDelay(backoff, attempts)

			// Assert
			assert.Equal(t, tt.want, got)
			assert.Positive(t, got)
		})
	}
}
