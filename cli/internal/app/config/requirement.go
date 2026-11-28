package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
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

func EngineSelected(c Configuration) error {
	if _, ok := c.Engine(); ok {
		return nil
	}
	if len(c.Engines) == 0 {
		return errors.New("engine: none is configured: declare one under engines")
	}
	names := strings.Join(slices.Sorted(maps.Keys(c.Engines)), ", ")
	return fmt.Errorf("engine: %s are configured and none is default: pass --engine or mark one default: true", names)
}
