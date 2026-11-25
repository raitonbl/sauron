package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
)

type Requirement func(Configuration) error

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

// Credentials leaves out an engine's token: its server may not ask for one.
func Credentials(c Configuration) error {
	var errs []error
	if c.Repository.IsSet() && c.Repository.Token == "" {
		errs = append(errs, fmt.Errorf("repository: a token is required: set repository.token, --repository-token or the %s_REPOSITORY_TOKEN environment variable", c.EnvPrefix))
	}
	for _, name := range slices.Sorted(maps.Keys(c.HTTP.Servers)) {
		if err := c.HTTP.Servers[name].Security.credentials(); err != nil {
			errs = append(errs, fmt.Errorf("http.servers %q: %w", name, err))
		}
	}
	return errors.Join(errs...)
}
