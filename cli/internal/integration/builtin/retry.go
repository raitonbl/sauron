package builtin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

// retried runs op again while it fails with workspace.ErrRetryable, up to retry.MaxAttempts
// tries, waiting retry.Backoff before the second and doubling after each. Any other result,
// service.ErrNotFound included, is returned at once: await owns the waiting for those.
func retried[T any](ctx context.Context, retry config.Retry, op func(context.Context) (T, error)) (T, error) {
	attempts := max(retry.MaxAttempts, 1)
	delay := retry.Backoff
	for attempt := 1; ; attempt++ {
		v, err := op(ctx)
		if err == nil || !errors.Is(err, workspace.ErrRetryable) {
			return v, err
		}
		if attempt == attempts {
			return v, fmt.Errorf("attempt %d of %d: %w", attempt, attempts, err)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return v, fmt.Errorf("%w after attempt %d: %w", ctx.Err(), attempt, err)
		case <-timer.C:
		}
		delay *= 2
	}
}

type retryingResolver struct {
	resolver
	retry config.Retry
}

func (r retryingResolver) Resolve(ctx context.Context, coordinate string) (service.Resolved, error) {
	return retried(ctx, r.retry, func(ctx context.Context) (service.Resolved, error) {
		return r.resolver.Resolve(ctx, coordinate)
	})
}

type retryingImages struct {
	imageReader
	retry config.Retry
}

func (r retryingImages) Digest(ctx context.Context, image string) (string, error) {
	return retried(ctx, r.retry, func(ctx context.Context) (string, error) { return r.imageReader.Digest(ctx, image) })
}

func (r retryingImages) Labels(ctx context.Context, image string) (map[string]string, error) {
	return retried(ctx, r.retry, func(ctx context.Context) (map[string]string, error) { return r.imageReader.Labels(ctx, image) })
}
