package builtin

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

var errTransient = workspace.Retryable(errBoom)

func TestRetriedAttempts(t *testing.T) {
	tests := []struct {
		name         string
		retry        config.Retry
		failures     []error
		wantCalls    int
		wantElapsed  time.Duration
		wantErr      error
		wantMsg      string
		wantResolved string
	}{
		{name: "one attempt, no retry", retry: config.Retry{MaxAttempts: 1, Backoff: 2 * time.Second}, failures: []error{errTransient}, wantCalls: 1, wantErr: workspace.ErrRetryable},
		{name: "a success needs no wait", retry: config.Retry{MaxAttempts: 3, Backoff: 2 * time.Second}, wantCalls: 1, wantResolved: "ok"},
		{name: "a transient failure then success", retry: config.Retry{MaxAttempts: 3, Backoff: 2 * time.Second}, failures: []error{errTransient}, wantCalls: 2, wantElapsed: 2 * time.Second, wantResolved: "ok"},
		{name: "the backoff doubles", retry: config.Retry{MaxAttempts: 3, Backoff: 2 * time.Second}, failures: []error{errTransient, errTransient}, wantCalls: 3, wantElapsed: 6 * time.Second, wantResolved: "ok"},
		{name: "gives up at max attempts", retry: config.Retry{MaxAttempts: 3, Backoff: 2 * time.Second}, failures: []error{errTransient, errTransient, errTransient}, wantCalls: 3, wantElapsed: 6 * time.Second, wantErr: workspace.ErrRetryable, wantMsg: "attempt 3 of 3: boom"},
		{name: "not found is never retried", retry: config.Retry{MaxAttempts: 3, Backoff: 2 * time.Second}, failures: []error{service.ErrNotFound}, wantCalls: 1, wantErr: service.ErrNotFound},
		{name: "another failure is never retried", retry: config.Retry{MaxAttempts: 3, Backoff: 2 * time.Second}, failures: []error{errBoom}, wantCalls: 1, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				calls := 0
				start := time.Now()

				// Act
				got, err := retried(t.Context(), tt.retry, func(context.Context) (string, error) {
					calls++
					if calls <= len(tt.failures) {
						return "", tt.failures[calls-1]
					}
					return "ok", nil
				})

				// Assert
				assert.Equal(t, tt.wantCalls, calls)
				assert.Equal(t, tt.wantElapsed, time.Since(start))
				assert.Equal(t, tt.wantResolved, got)
				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
				} else {
					require.NoError(t, err)
				}
				if tt.wantMsg != "" {
					assert.EqualError(t, err, tt.wantMsg)
				}
			})
		})
	}
}

func TestRetriedStopsWhenTheContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		calls := 0

		// Act
		_, err := retried(ctx, config.Retry{MaxAttempts: 5, Backoff: 2 * time.Second}, func(context.Context) (string, error) {
			calls++
			return "", errTransient
		})

		// Assert
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.ErrorIs(t, err, workspace.ErrRetryable)
		assert.Equal(t, 1, calls)
	})
}

func TestRetryingResolverRetriesTheRegistry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		inner := &MockBasedResolver{}
		inner.Test(t)
		inner.On("Resolve", mock.Anything, "g:a:1").Return(service.Resolved{}, errTransient).Once()
		inner.On("Resolve", mock.Anything, "g:a:1").Return(service.Resolved{URL: "u"}, nil).Once()
		r := retryingResolver{resolver: inner, retry: config.Retry{MaxAttempts: 2, Backoff: time.Second}}

		// Act
		got, err := r.Resolve(t.Context(), "g:a:1")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "u", got.URL)
		inner.AssertExpectations(t)
	})
}

func TestRetryingImagesRetryTheRegistry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		inner := &MockBasedImageReader{}
		inner.Test(t)
		inner.On("Digest", mock.Anything, appImage).Return("", errTransient).Once()
		inner.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
		inner.On("Labels", mock.Anything, appImage).Return(nil, errTransient).Once()
		inner.On("Labels", mock.Anything, appImage).Return(map[string]string{"a": "b"}, nil).Once()
		r := retryingImages{imageReader: inner, retry: config.Retry{MaxAttempts: 2, Backoff: time.Second}}

		// Act
		digest, digestErr := r.Digest(t.Context(), appImage)
		labels, labelsErr := r.Labels(t.Context(), appImage)

		// Assert
		require.NoError(t, digestErr)
		require.NoError(t, labelsErr)
		assert.Equal(t, appDigest, digest)
		assert.Equal(t, map[string]string{"a": "b"}, labels)
		inner.AssertExpectations(t)
	})
}
