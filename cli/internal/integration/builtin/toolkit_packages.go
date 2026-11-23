package builtin

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

var errIntegrity = errors.New("builtin: package integrity")

func (t *toolkit) registry(eco service.Ecosystem) (registry, error) {
	r, ok := t.registries[eco]
	if !ok {
		return registry{}, fmt.Errorf("%w: %q", service.ErrUnknownEcosystem, eco)
	}
	return r, nil
}

// resolve waits for the registry to have the package.
func (t *toolkit) resolve(ctx context.Context, eco service.Ecosystem, coordinate string) (service.Resolved, error) {
	r, err := t.registry(eco)
	if err != nil {
		return service.Resolved{}, err
	}
	return await(ctx, r.pullWait, func(ctx context.Context) (service.Resolved, error) {
		return r.resolver.Resolve(ctx, coordinate)
	})
}

func (t *toolkit) PackageShouldExist(ctx context.Context, eco service.Ecosystem, coordinate string) error {
	_, err := t.resolve(ctx, eco, coordinate)
	return err
}

func (t *toolkit) PackageShouldNotExist(ctx context.Context, eco service.Ecosystem, coordinate string) error {
	r, err := t.registry(eco)
	if err != nil {
		return err
	}
	resolved, err := r.resolver.Resolve(ctx, coordinate)
	switch {
	case errors.Is(err, service.ErrNotFound):
		return nil
	case err != nil:
		return err
	default:
		return fmt.Errorf("%w: the %s package %s exists: %s", expect.ErrNotMet, eco, coordinate, resolved.URL)
	}
}

// PackageIsDownloaded keys the file by its URL, so a SNAPSHOT whose newest build moved is
// fetched anew.
func (t *toolkit) PackageIsDownloaded(ctx context.Context, eco service.Ecosystem, coordinate, alias string) (context.Context, error) {
	r, err := t.resolve(ctx, eco, coordinate)
	if err != nil {
		return ctx, err
	}
	_, err = t.ws.Fetch(ctx, r.URL, r.Name, alias, false, func(ctx context.Context, w io.Writer) error {
		return t.fetchPackage(ctx, r, w)
	})
	return ctx, err
}

// fetchPackage makes one attempt, checked against the registry's checksum when it
// publishes one.
func (t *toolkit) fetchPackage(ctx context.Context, r service.Resolved, w io.Writer) error {
	if r.Verify == nil {
		return t.downloader.DownloadAuthorized(ctx, r.URL, r.Authorization, nil, w)
	}
	h, want := r.Verify()
	if err := t.downloader.DownloadAuthorized(ctx, r.URL, r.Authorization, nil, io.MultiWriter(w, h)); err != nil {
		return err
	}
	if got := h.Sum(nil); !bytes.Equal(got, want) {
		return fmt.Errorf("%w: %s: the digest is %s, the registry says %s", errIntegrity, workspace.RedactURL(r.URL), hex.EncodeToString(got), hex.EncodeToString(want))
	}
	return nil
}

// onText checks the content of the scenario file alias.
func (t *toolkit) onText(alias string, check textCheck) error {
	return t.onFile(alias, func(p string) error {
		content, err := os.ReadFile(p)
		if err != nil {
			return fmt.Errorf("builtin: file %s: %w", alias, err)
		}
		return checkText("file "+alias, content, check)
	})
}

func (t *toolkit) FileShouldContain(_ context.Context, file, text string) error {
	return t.onText(file, contains(text))
}

func (t *toolkit) FileShouldNotContain(_ context.Context, file, text string) error {
	return t.onText(file, notContains(text))
}

func (t *toolkit) FileShouldMatch(_ context.Context, file string, re *regexp.Regexp) error {
	return t.onText(file, matches(re))
}

func (t *toolkit) FileShouldNotMatch(_ context.Context, file string, re *regexp.Regexp) error {
	return t.onText(file, notMatches(re))
}
