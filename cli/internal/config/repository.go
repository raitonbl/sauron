package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrInvalid is returned for a configuration whose repository or engines are malformed,
// or whose engine cannot be selected.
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
// `$ref: repository`, or a separate engine of its own kind, with the keys of its kind.
// Either may be marked `default: true`.
type Engine struct {
	Ref  string `mapstructure:"$ref"`
	Kind string `mapstructure:"kind"`
	// Default marks the engine the scenarios run on when --engine names none; at most
	// one engine may have it.
	Default bool `mapstructure:"default"`
	// URL, Namespace and Token reach an argo-workflows engine: its Argo Server, the
	// namespace its workflow templates are in, and a bearer token when the server
	// requires one.
	URL       string `mapstructure:"url"`
	Namespace string `mapstructure:"namespace"`
	Token     string `mapstructure:"token"`
	// RefParameter is the parameter of an argo-workflows template that receives the
	// Git ref, a branch name or a commit SHA.
	RefParameter string `mapstructure:"refParameter"`
	// Unknown holds the keys no engine has, which validation rejects.
	Unknown map[string]any `mapstructure:",remain"`
}

// IsRepository reports whether the engine is the repository's own CI.
func (e Engine) IsRepository() bool {
	return e.Ref == RefRepository
}

// validate checks the shape of what the configuration names: a known repository kind
// with its token, engines that either point at the repository or are a known kind
// with the keys it needs, and at most one default engine. Whether a repository or an
// engine is needed at all is left to the command that runs scenarios.
func (c Configuration) validate() error {
	errs := []error{c.Repository.validate()}
	var defaults []string
	for _, name := range c.engineNames() {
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
	errs = append(errs, c.validatePlugins())
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return nil
}

// selectEngine returns the name of the engine the scenarios run on: name, which must
// be configured, else the default engine, else none.
func (c Configuration) selectEngine(name string) (string, error) {
	if name != "" {
		if _, ok := c.Engines[name]; !ok {
			return "", fmt.Errorf("%w: engine %q is not configured; the engines are: %s", ErrInvalid, name, strings.Join(c.engineNames(), ", "))
		}
		return name, nil
	}
	for _, n := range c.engineNames() {
		if c.Engines[n].Default {
			return n, nil
		}
	}
	return "", nil
}

// engineNames returns the names of the engines, sorted.
func (c Configuration) engineNames() []string {
	names := make([]string, 0, len(c.Engines))
	for name := range c.Engines {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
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
		return e.validateArgo()
	default:
		return fmt.Errorf("unknown kind %q", e.Kind)
	}
}

// validateArgo checks an argo-workflows engine names its server, its namespace and
// its refParameter, and no key it does not have.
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
	if unknown := e.unknownKeys(); len(unknown) > 0 {
		errs = append(errs, fmt.Errorf("unknown keys %s", strings.Join(unknown, ", ")))
	}
	return errors.Join(errs...)
}

// unknownKeys returns the keys no engine has, sorted.
func (e Engine) unknownKeys() []string {
	keys := make([]string, 0, len(e.Unknown))
	for key := range e.Unknown {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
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
	extra = append(extra, e.unknownKeys()...)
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
