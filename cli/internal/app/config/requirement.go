package config

import (
	"errors"
	"fmt"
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

// Credentials requires the token of the repository, when the configuration names one.
// An engine's token is optional: its server may not ask for one.
func Credentials(c Configuration) error {
	if c.Repository.IsSet() && c.Repository.Token == "" {
		return errors.New("repository: a token is required: set repository.token, --repository-token or the REPOSITORY_TOKEN environment variable")
	}
	return nil
}
