package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

const KindArgoWorkflows = "argo-workflows"

// RefRepository is the only value of an engine's `$ref`: the engine is the
// repository's own CI.
const RefRepository = "repository"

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
	errs = append(errs, checkNoCredentials("url", e.URL, "set token"))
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
