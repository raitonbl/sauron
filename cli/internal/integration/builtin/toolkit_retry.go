package builtin

import (
	"context"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

type retryingResolver struct {
	resolver
	retry config.Retry
}

func (r retryingResolver) Resolve(ctx context.Context, coordinate string) (service.Resolved, error) {
	return workspace.Retry(ctx, r.retry, func(ctx context.Context) (service.Resolved, error) {
		return r.resolver.Resolve(ctx, coordinate)
	})
}

type retryingImages struct {
	imageReader
	retry config.Retry
}

func (r retryingImages) Digest(ctx context.Context, image string) (string, error) {
	return workspace.Retry(ctx, r.retry, func(ctx context.Context) (string, error) { return r.imageReader.Digest(ctx, image) })
}

func (r retryingImages) Labels(ctx context.Context, image string) (map[string]string, error) {
	return workspace.Retry(ctx, r.retry, func(ctx context.Context) (map[string]string, error) { return r.imageReader.Labels(ctx, image) })
}
