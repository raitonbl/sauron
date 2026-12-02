package service

import (
	"context"
	"errors"
	"fmt"
	"hash"
	"slices"
)

// Wrapped by a registry tool when the registry answers that it does not have the package or the
// image, so a sentence that waits for one tries again.
var ErrNotFound = errors.New("service: not found")

type Label struct {
	Name, Value string
}

type ResolvedPackage struct {
	URL  string
	Name string
	// The Authorization header value the registry's host file gives for URL, such as ~/.npmrc's
	// token; "" when http.servers holds the credentials, or none do.
	Authorization string
	// Starts the integrity check of one attempt: the bytes fetched from URL are written to the
	// hash, whose sum must be want. nil checks nothing.
	Verify func() (h hash.Hash, want []byte)
}

// A coordinate is exact: groupId:artifactId[:extension[:classifier]]:version for Maven,
// name@version for npm.
type Packages interface {
	// It waits while the registry answers not found, up to registries.<eco>.pull_wait.
	PackageShouldExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// Checked once.
	PackageShouldNotExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// It waits as PackageShouldExist does; the file is verified against the registry's
	// checksum.
	PackageIsDownloaded(ctx context.Context, eco PackageEcosystem, coordinate, alias string) (context.Context, error)
}

// Only the manifest and the config are read, with no daemon. A reference with neither a
// tag nor a digest is refused.
type Images interface {
	// It waits while the registry answers not found, up to registries.container.pull_wait.
	ImageShouldExist(ctx context.Context, image string) error
	// Checked once.
	ImageShouldNotExist(ctx context.Context, image string) error
	// Read from the config of registries.container.platform.
	ImageShouldHaveLabels(ctx context.Context, image string, labels []Label) error
	// Both references have the same digest.
	ImageShouldBeImage(ctx context.Context, image, other string) error
	// The digest as published, an index's for a multi-arch tag.
	ImageDigestIsSaved(ctx context.Context, image, key string) (context.Context, error)
}

// Carries no prefix: whoever returns it adds its own.
var ErrUnknownEcosystem = errors.New("unknown ecosystem")

type PackageEcosystem string

const (
	PackageEcosystemMaven PackageEcosystem = "maven"
	PackageEcosystemNPM   PackageEcosystem = "npm"
)

var PackageEcosystems = []PackageEcosystem{PackageEcosystemMaven, PackageEcosystemNPM}

func (e *PackageEcosystem) UnmarshalText(text []byte) error {
	if !slices.Contains(PackageEcosystems, PackageEcosystem(text)) {
		return fmt.Errorf("service: %w: %q", ErrUnknownEcosystem, text)
	}
	*e = PackageEcosystem(text)
	return nil
}
