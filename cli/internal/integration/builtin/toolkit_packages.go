package builtin

import (
	"context"
	"fmt"
	"io"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

func (t *toolkit) registry(eco service.PackageEcosystem) (registry, error) {
	r, ok := t.registries[eco]
	if !ok {
		return registry{}, fmt.Errorf("builtin: %w: %q", service.ErrUnknownEcosystem, eco)
	}
	return r, nil
}

// resolve waits for the registry to have the package.
func (t *toolkit) resolve(ctx context.Context, eco service.PackageEcosystem, coordinate string) (service.Resolved, error) {
	r, err := t.registry(eco)
	if err != nil {
		return service.Resolved{}, err
	}
	return await(ctx, t.poll, r.pullWait, func(ctx context.Context) (service.Resolved, error) {
		return r.resolver.Resolve(ctx, coordinate)
	})
}

func (t *toolkit) PackageShouldExist(ctx context.Context, eco service.PackageEcosystem, coordinate string) error {
	_, err := t.resolve(ctx, eco, coordinate)
	return err
}

func (t *toolkit) PackageShouldNotExist(ctx context.Context, eco service.PackageEcosystem, coordinate string) error {
	r, err := t.registry(eco)
	if err != nil {
		return err
	}
	resolved, err := r.resolver.Resolve(ctx, coordinate)
	return absent(resolved, err, func(r service.Resolved) string {
		return fmt.Sprintf("the %s package %s exists: %s", eco, coordinate, r.URL)
	})
}

// PackageIsDownloaded keys the file by its URL, so a SNAPSHOT whose newest build moved is
// fetched anew; it is checked against the registry's checksum when it publishes one.
func (t *toolkit) PackageIsDownloaded(ctx context.Context, eco service.PackageEcosystem, coordinate, alias string) (context.Context, error) {
	r, err := t.resolve(ctx, eco, coordinate)
	if err != nil {
		return ctx, err
	}
	fetch := func(ctx context.Context, w io.Writer) error {
		return t.downloader.DownloadAuthorized(ctx, r.URL, r.Authorization, nil, w)
	}
	_, err = t.ws.Fetch(ctx, workspace.Source{Key: r.URL, Name: r.Name}, alias, verified(fetch, workspace.RedactURL(r.URL), r.Verify))
	return ctx, err
}
