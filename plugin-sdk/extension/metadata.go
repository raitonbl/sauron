package extension

import (
	"errors"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
)

// Metadata is what a plugin says about itself: Sauron shows it and records it in the
// report. Name and Version are required.
type Metadata struct {
	Name        string // required
	Description string // optional
	Version     string // required
	Kind        string // optional: free text, such as "package", "image" or "notification"
}

// check reports every missing field at once.
func (m Metadata) check() error {
	var errs []error
	if strings.TrimSpace(m.Name) == "" {
		errs = append(errs, errors.New("extension: metadata: name is required"))
	}
	if strings.TrimSpace(m.Version) == "" {
		errs = append(errs, errors.New("extension: metadata: version is required"))
	}
	return errors.Join(errs...)
}

func (m Metadata) encode() *extensionpb.Metadata {
	return &extensionpb.Metadata{Name: m.Name, Description: m.Description, Version: m.Version, Kind: m.Kind}
}
