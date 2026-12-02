package builtin

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

var errTransient = workspace.Retryable(errBoom)

func TestRetryingResolverRetriesTheRegistry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		inner := &MockBasedResolver{}
		inner.Test(t)
		inner.On("Resolve", mock.Anything, "g:a:1").Return(service.ResolvedPackage{}, errTransient).Once()
		inner.On("Resolve", mock.Anything, "g:a:1").Return(service.ResolvedPackage{URL: "u"}, nil).Once()
		r := retryingResolver{resolver: inner, retry: config.Retry{MaxAttempts: 2, Backoff: time.Second}}

		// Act
		got, err := r.Resolve(t.Context(), "g:a:1")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, "u", got.URL)
		inner.AssertExpectations(t)
	})
}

func TestRetryingImageReaderRetriesTheRegistry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		inner := &MockBasedImageReader{}
		inner.Test(t)
		inner.On("Digest", mock.Anything, appImage).Return("", errTransient).Once()
		inner.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
		inner.On("Labels", mock.Anything, appImage).Return(nil, errTransient).Once()
		inner.On("Labels", mock.Anything, appImage).Return(map[string]string{"a": "b"}, nil).Once()
		r := retryingImageReader{imageReader: inner, retry: config.Retry{MaxAttempts: 2, Backoff: time.Second}}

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

func TestRetryingResolverKeepsTheWordingOfAFailureItDidNotRetry(t *testing.T) {
	// Arrange
	notFound := fmt.Errorf("maven: %q: %w", "g:a:1", service.ErrNotFound)
	inner := &MockBasedResolver{}
	inner.Test(t)
	inner.On("Resolve", mock.Anything, "g:a:1").Return(service.ResolvedPackage{}, notFound).Once()
	r := retryingResolver{resolver: inner, retry: config.Retry{MaxAttempts: 3, Backoff: time.Second}}

	// Act
	_, err := r.Resolve(t.Context(), "g:a:1")

	// Assert
	require.ErrorIs(t, err, service.ErrNotFound)
	assert.EqualError(t, err, `maven: "g:a:1": service: not found`)
	inner.AssertExpectations(t)
}
