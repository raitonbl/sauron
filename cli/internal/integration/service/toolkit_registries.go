package service

import (
	"context"
	"errors"
	"fmt"
	"hash"
	"slices"
)

// ErrNotFound is wrapped by a registry tool when the registry answers that it does not
// have the package or the image, so a sentence that waits for one tries again.
var ErrNotFound = errors.New("service: not found")

type Label struct {
	Name, Value string
}

type Resolved struct {
	URL  string
	Name string
	// Authorization is the Authorization header the registry's host file gives for URL,
	// such as ~/.npmrc's token; "" when http.servers holds the credentials, or none do.
	Authorization string
	// Verify starts the integrity check of one attempt: the bytes fetched from URL are
	// written to the hash, whose sum must be want. nil checks nothing.
	Verify func() (h hash.Hash, want []byte)
}

// Packages checks and fetches the packages of a Maven or an npm registry, each named by
// an exact coordinate: groupId:artifactId[:extension[:classifier]]:version for Maven,
// name@version for npm. A coordinate that does not parse fails, naming the expected form.
type Packages interface {
	// It waits while the registry answers not found, up to registries.<eco>.pull_wait.
	PackageShouldExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// Checked once.
	PackageShouldNotExist(ctx context.Context, eco PackageEcosystem, coordinate string) error
	// It waits as PackageShouldExist does, then fetches the file, verified against the
	// registry's checksum, as a scenario file.
	PackageIsDownloaded(ctx context.Context, eco PackageEcosystem, coordinate, alias string) (context.Context, error)
}

// Images checks OCI images in their registry, reading only their manifest and config,
// with no daemon. An image is a reference with a tag or a digest; one with neither is
// refused.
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

// ErrUnknownEcosystem has no prefix: whoever returns it adds its own.
var ErrUnknownEcosystem = errors.New("unknown ecosystem")

// PackageEcosystem is a registry a package can be looked up in.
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
