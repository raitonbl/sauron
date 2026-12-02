package builtin

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

type retryingResolver struct {
	resolver
	retry config.Retry
}

func (r retryingResolver) Resolve(ctx context.Context, coordinate string) (service.ResolvedPackage, error) {
	return workspace.Retry(ctx, r.retry, func(ctx context.Context) (service.ResolvedPackage, error) {
		return r.resolver.Resolve(ctx, coordinate)
	})
}

type retryingImageReader struct {
	imageReader
	retry config.Retry
}

func (r retryingImageReader) Digest(ctx context.Context, image string) (string, error) {
	return workspace.Retry(ctx, r.retry, func(ctx context.Context) (string, error) { return r.imageReader.Digest(ctx, image) })
}

func (r retryingImageReader) Labels(ctx context.Context, image string) (map[string]string, error) {
	return workspace.Retry(ctx, r.retry, func(ctx context.Context) (map[string]string, error) { return r.imageReader.Labels(ctx, image) })
}
