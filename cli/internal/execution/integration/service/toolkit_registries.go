package service

import (
	"errors"
	"fmt"
	"slices"
)

// Wrapped by a registry tool when the registry answers that it does not have the package or the
// image, so a sentence that waits for one tries again.
var ErrNotFound = errors.New("service: not found")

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
