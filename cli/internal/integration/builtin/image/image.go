// Package image reads an OCI image from its registry, with no daemon: whether it exists,
// its digest and its labels.
package image

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"slices"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

var (
	errReference = errors.New("image: reference")
	errPlatform  = errors.New("image: platform")
)

// Reader reads images through the host's keychain (Docker's and Podman's logins).
type Reader struct {
	transport http.RoundTripper
	keychain  authn.Keychain
	platform  v1.Platform
}

// New reads labels from the image of platform, os/arch[/variant], linux and the host's
// architecture when empty. Requests go through base, which carries the TLS and proxy
// settings; nil is the library's default transport.
func New(base http.RoundTripper, platform string) (*Reader, error) {
	if platform == "" {
		platform = "linux/" + runtime.GOARCH
	}
	p, err := v1.ParsePlatform(platform)
	if err != nil || p.OS == "" || p.Architecture == "" {
		return nil, fmt.Errorf("%w %q: want os/arch[/variant]", errPlatform, platform)
	}
	return &Reader{transport: base, keychain: authn.DefaultKeychain, platform: *p}, nil
}

// Digest is the digest of the reference as published: the index's, for a multi-arch tag.
// An image the registry does not have wraps service.ErrNotFound.
func (r *Reader) Digest(ctx context.Context, image string) (string, error) {
	ref, err := parse(image)
	if err != nil {
		return "", err
	}
	d, err := remote.Head(ref, r.options(ctx)...)
	if err != nil {
		return "", wrap(image, err)
	}
	return d.Digest.String(), nil
}

// Labels are those of the configured platform's image. An image the registry does not
// have wraps service.ErrNotFound.
func (r *Reader) Labels(ctx context.Context, image string) (map[string]string, error) {
	ref, err := parse(image)
	if err != nil {
		return nil, err
	}
	desc, err := remote.Get(ref, r.options(ctx)...)
	if err != nil {
		return nil, wrap(image, err)
	}
	img, err := r.platformImage(desc)
	if err != nil {
		return nil, wrap(image, err)
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, wrap(image, err)
	}
	return cfg.Config.Labels, nil
}

func (r *Reader) options(ctx context.Context) []remote.Option {
	opts := []remote.Option{remote.WithContext(ctx), remote.WithAuthFromKeychain(r.keychain)}
	if r.transport != nil {
		opts = append(opts, remote.WithTransport(r.transport))
	}
	return opts
}

// platformImage is the image itself, or the index's child for the platform.
func (r *Reader) platformImage(desc *remote.Descriptor) (v1.Image, error) {
	if !desc.MediaType.IsIndex() {
		img, err := desc.Image()
		if err != nil {
			return nil, fmt.Errorf("manifest: %w", err)
		}
		return img, nil
	}
	idx, err := desc.ImageIndex()
	if err != nil {
		return nil, fmt.Errorf("index: %w", err)
	}
	m, err := idx.IndexManifest()
	if err != nil {
		return nil, fmt.Errorf("index: %w", err)
	}
	i := slices.IndexFunc(m.Manifests, func(d v1.Descriptor) bool {
		return d.Platform != nil && d.Platform.Satisfies(r.platform)
	})
	if i < 0 {
		return nil, fmt.Errorf("%w: the index has no image for %s", errPlatform, r.platform)
	}
	img, err := idx.Image(m.Manifests[i].Digest)
	if err != nil {
		return nil, fmt.Errorf("index: %w", err)
	}
	return img, nil
}

// parse refuses a reference with neither a tag nor a digest: there is no implicit latest.
func parse(image string) (name.Reference, error) {
	ref, err := name.ParseReference(image, name.WithDefaultTag(""))
	if err != nil {
		return nil, fmt.Errorf("%w %q: %w", errReference, image, err)
	}
	if ref.Identifier() == "" {
		return nil, fmt.Errorf("%w %q: want repository:tag or repository@digest", errReference, image)
	}
	return ref, nil
}

// wrap names the image. A missing one wraps service.ErrNotFound; a registry that fails
// with a 5xx or 429, or cannot be reached, wraps workspace.ErrRetryable, so a wait for
// the image outlasts it.
func wrap(image string, err error) error {
	te, ok := errors.AsType[*transport.Error](err)
	switch {
	case ok && te.StatusCode == http.StatusNotFound:
		return fmt.Errorf("image: %q: %w: %w", image, service.ErrNotFound, err)
	case ok && workspace.RetryableStatus(te.StatusCode), !ok && isNetwork(err):
		return workspace.Retryable(fmt.Errorf("image: %q: %w", image, err))
	}
	return fmt.Errorf("image: %q: %w", image, err)
}

// isNetwork is a failure to reach the registry; a ctx that ended is not one.
func isNetwork(err error) bool {
	_, ok := errors.AsType[net.Error](err)
	return ok && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}
