package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

var ErrInvalid = errors.New("config: invalid")

const (
	KindGitLab = "gitlab"
	KindGitHub = "github"
)

const KindArgoWorkflows = "argo-workflows"

// RefRepository is the only value of an engine's `$ref`: the engine is the
// repository's own CI.
const RefRepository = "repository"

type Repository struct {
	Kind  string `mapstructure:"kind"`
	URL   string `mapstructure:"url"`
	Token string `mapstructure:"token"`
}

func (r Repository) IsSet() bool {
	return r.Kind != "" || r.URL != "" || r.Token != ""
}

type Engine struct {
	Ref          string         `mapstructure:"$ref"`
	Kind         string         `mapstructure:"kind"`
	Default      bool           `mapstructure:"default"`
	URL          string         `mapstructure:"url"`
	Namespace    string         `mapstructure:"namespace"`
	Token        string         `mapstructure:"token"`
	RefParameter string         `mapstructure:"refParameter"`
	Concurrency  *int           `mapstructure:"concurrency"`
	Unknown      map[string]any `mapstructure:",remain"`
}

func (e Engine) IsRepository() bool {
	return e.Ref == RefRepository
}

// validate leaves to the command that runs scenarios whether a repository or an engine is needed at all.
func (c Configuration) validate(envPrefix string) error {
	errs := []error{c.Repository.validate()}
	var defaults []string
	for _, name := range slices.Sorted(maps.Keys(c.Engines)) {
		e := c.Engines[name]
		if err := e.validate(c.Repository); err != nil {
			errs = append(errs, fmt.Errorf("engine %q: %w", name, err))
		}
		if e.Default {
			defaults = append(defaults, name)
		}
	}
	if len(defaults) > 1 {
		errs = append(errs, fmt.Errorf("engines %s are all default: mark at most one default: true", strings.Join(defaults, ", ")))
	}
	errs = append(errs, c.validatePlugins(), c.validateTypes(), c.HTTP.validate(c.Repository),
		c.Registries.validate(c.HTTP.Servers), c.Execution.validate(), c.Execution.Commands.validate(envPrefix), c.Archive.validate())
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

func (c Configuration) selectEngine(name string) (string, error) {
	if name != "" {
		if _, ok := c.Engines[name]; !ok {
			return "", fmt.Errorf("%w: engine %q is not configured; the engines are: %s", ErrInvalid, name, strings.Join(slices.Sorted(maps.Keys(c.Engines)), ", "))
		}
		return name, nil
	}
	for _, n := range slices.Sorted(maps.Keys(c.Engines)) {
		if c.Engines[n].Default {
			return n, nil
		}
	}
	return "", nil
}

func (r Repository) isGit() bool {
	return r.Kind == KindGitLab || r.Kind == KindGitHub
}

func (r Repository) validate() error {
	switch {
	case !r.IsSet():
		return nil
	case !r.isGit():
		return oneOf("repository: kind", r.Kind, KindGitLab, KindGitHub)
	default:
		return nil
	}
}

func (e Engine) validate(repository Repository) error {
	var err error
	if e.Concurrency != nil && *e.Concurrency < 1 {
		err = fmt.Errorf("concurrency %d: at least 1", *e.Concurrency)
	}
	return errors.Join(err, e.validateKind(repository))
}

func (e Engine) validateKind(repository Repository) error {
	if e.Ref != "" {
		return e.validateRef(repository)
	}
	switch e.Kind {
	case "":
		return fmt.Errorf("a kind or $ref: %s is required", RefRepository)
	case KindGitLab, KindGitHub:
		return fmt.Errorf("kind %s is the repository's own CI: write $ref: %s", e.Kind, RefRepository)
	case KindArgoWorkflows:
		return e.validateArgo()
	default:
		return fmt.Errorf("unknown kind %q", e.Kind)
	}
}

func (e Engine) validateArgo() error {
	var errs []error
	if e.URL == "" {
		errs = append(errs, errors.New("url is required: the address of the Argo Server"))
	}
	if e.Namespace == "" {
		errs = append(errs, errors.New("namespace is required: the namespace of the workflow templates"))
	}
	if e.RefParameter == "" {
		errs = append(errs, errors.New("refParameter is required: the workflow parameter that receives the Git ref"))
	}
	if unknown := slices.Sorted(maps.Keys(e.Unknown)); len(unknown) > 0 {
		errs = append(errs, fmt.Errorf("unknown keys %s", strings.Join(unknown, ", ")))
	}
	return errors.Join(errs...)
}

func (e Engine) validateRef(repository Repository) error {
	var extra []string
	if e.Kind != "" {
		extra = append(extra, "kind")
	}
	if e.URL != "" {
		extra = append(extra, "url")
	}
	if e.Namespace != "" {
		extra = append(extra, "namespace")
	}
	if e.Token != "" {
		extra = append(extra, "token")
	}
	if e.RefParameter != "" {
		extra = append(extra, "refParameter")
	}
	extra = append(extra, slices.Sorted(maps.Keys(e.Unknown))...)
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
