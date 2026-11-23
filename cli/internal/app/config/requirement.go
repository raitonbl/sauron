package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Requirement is what a command needs of a loaded Configuration beyond its structure.
type Requirement func(Configuration) error

// Require checks every requirement and reports all the failures at once.
func (c Configuration) Require(needs ...Requirement) error {
	var errs []error
	for _, need := range needs {
		errs = append(errs, need(c))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

// Credentials requires the token of the repository, when the configuration names one, and
// the secrets of every HTTP server. An engine's token is optional: its server may not ask for one.
func Credentials(c Configuration) error {
	var errs []error
	if c.Repository.IsSet() && c.Repository.Token == "" {
		errs = append(errs, errors.New("repository: a token is required: set repository.token, --repository-token or the REPOSITORY_TOKEN environment variable"))
	}
	for _, name := range slices.Sorted(maps.Keys(c.HTTP.Servers)) {
		if err := c.HTTP.Servers[name].Security.credentials(); err != nil {
			errs = append(errs, fmt.Errorf("http.servers %q: %w", name, err))
		}
	}
	return errors.Join(errs...)
}
