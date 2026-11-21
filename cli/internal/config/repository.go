package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrInvalid is returned for a configuration whose repository or engines are malformed.
var ErrInvalid = errors.New("config: invalid")

// The repository kinds.
const (
	KindGitLab = "gitlab"
	KindGitHub = "github"
)

// KindArgoWorkflows is the kind of an Argo Workflows engine.
const KindArgoWorkflows = "argo-workflows"

// RefRepository is the only value of an engine's `$ref`: the engine is the
// repository's own CI.
const RefRepository = "repository"

// Repository is the one Git host every scenario works on. Kind is empty when the
// configuration names none; a command that needs one says so.
type Repository struct {
	Kind  string `mapstructure:"kind"`
	URL   string `mapstructure:"url"`
	Token string `mapstructure:"token"`
}

// IsSet reports whether the configuration names a repository.
func (r Repository) IsSet() bool {
	return r.Kind != "" || r.URL != "" || r.Token != ""
}

// Engine is one workflow engine: either the repository's own CI, written
// `$ref: repository`, or a separate engine of its own kind. Settings holds every other
// key of a separate engine, read by its provider.
type Engine struct {
	Ref          string         `mapstructure:"$ref"`
	Kind         string         `mapstructure:"kind"`
	URL          string         `mapstructure:"url"`
	RefParameter string         `mapstructure:"refParameter"`
	Settings     map[string]any `mapstructure:",remain"`
}

// IsRepository reports whether the engine is the repository's own CI.
func (e Engine) IsRepository() bool {
	return e.Ref == RefRepository
}

// validate checks the shape of what the configuration names: a known repository kind
// with its token, and engines that either point at the repository or are a known kind
// with the keys it needs. Whether a repository or an engine is needed at all is left to
// the command that runs scenarios.
func (c Configuration) validate() error {
	errs := []error{c.Repository.validate()}
	names := make([]string, 0, len(c.Engines))
	for name := range c.Engines {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := c.Engines[name].validate(c.Repository); err != nil {
			errs = append(errs, fmt.Errorf("engine %q: %w", name, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

func (r Repository) validate() error {
	switch {
	case !r.IsSet():
		return nil
	case r.Kind != KindGitLab && r.Kind != KindGitHub:
		return fmt.Errorf("repository: kind %q is not %s or %s", r.Kind, KindGitLab, KindGitHub)
	case r.Token == "":
		return errors.New("repository: a token is required: set repository.token, --repository-token or the REPOSITORY_TOKEN environment variable")
	default:
		return nil
	}
}

func (e Engine) validate(repository Repository) error {
	if e.Ref != "" {
		return e.validateRef(repository)
	}
	switch e.Kind {
	case "":
		return fmt.Errorf("a kind or $ref: %s is required", RefRepository)
	case KindGitLab, KindGitHub:
		return fmt.Errorf("kind %s is the repository's own CI: write $ref: %s", e.Kind, RefRepository)
	case KindArgoWorkflows:
		if e.RefParameter == "" {
			return errors.New("refParameter is required: the workflow parameter that receives the Git ref")
		}
		return nil
	default:
		return fmt.Errorf("unknown kind %q", e.Kind)
	}
}

func (e Engine) validateRef(repository Repository) error {
	var extra []string
	if e.Kind != "" {
		extra = append(extra, "kind")
	}
	if e.URL != "" {
		extra = append(extra, "url")
	}
	if e.RefParameter != "" {
		extra = append(extra, "refParameter")
	}
	for key := range e.Settings {
		extra = append(extra, key)
	}
	slices.Sort(extra)
	switch {
	case e.Ref != RefRepository:
		return fmt.Errorf("$ref %q: only %s is supported", e.Ref, RefRepository)
	case len(extra) > 0:
		return fmt.Errorf("$ref: %s takes no other key, found %s", RefRepository, strings.Join(extra, ", "))
	case !repository.IsSet():
		return fmt.Errorf("$ref: %s, but the configuration names no repository", RefRepository)
	default:
		return nil
	}
}
