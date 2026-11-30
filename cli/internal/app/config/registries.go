package config

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	ProviderDocker = "docker"
	ProviderPodman = "podman"
)

const (
	ClientAuto = "auto"
	ClientNpm  = "npm"
	ClientPnpm = "pnpm"
	ClientYarn = "yarn"
)

// No secret here: a registry's credentials are those of its http.servers entry, or the host's own.
type Registries struct {
	Maven     Registry          `mapstructure:"maven"`
	Npm       NpmRegistry       `mapstructure:"npm"`
	Container ContainerRegistry `mapstructure:"container"`
}

// MaxAttempts tries, Backoff before the second, doubling after each.
type Retry struct {
	MaxAttempts int           `mapstructure:"max_attempts"`
	Backoff     time.Duration `mapstructure:"backoff"`
}

func (r Retry) validate(key string) error {
	if r.MaxAttempts < 1 {
		return fmt.Errorf("%s.max_attempts %d: at least 1", key, r.MaxAttempts)
	}
	return nil
}

type Registry struct {
	Server   string        `mapstructure:"server"`
	PullWait time.Duration `mapstructure:"pull_wait"`
	Retry    `mapstructure:",squash"`
}

type NpmRegistry struct {
	Registry `mapstructure:",squash"`
	Client   string `mapstructure:"client"`
}

type ContainerRegistry struct {
	Provider string        `mapstructure:"provider"`
	PullWait time.Duration `mapstructure:"pull_wait"`
	Platform string        `mapstructure:"platform"`
	Retry    `mapstructure:",squash"`
}

func (r Registries) validate(servers map[string]Server) error {
	errs := []error{r.Maven.validate("maven", servers), r.Npm.validate(servers), r.Container.validate("registries.container")}
	if p := r.Container.Provider; p != ProviderDocker && p != ProviderPodman {
		errs = append(errs, notOneOfError("registries.container.provider", p, ProviderDocker, ProviderPodman))
	}
	return errors.Join(errs...)
}

// An empty client is auto: the defaults would have set it.
func (r NpmRegistry) validate(servers map[string]Server) error {
	err := r.Registry.validate("npm", servers)
	if !slices.Contains([]string{"", ClientAuto, ClientNpm, ClientPnpm, ClientYarn}, r.Client) {
		err = errors.Join(err, notOneOfError("registries.npm.client", r.Client, ClientAuto, ClientNpm, ClientPnpm, ClientYarn))
	}
	return err
}

func (r Registry) validate(name string, servers map[string]Server) error {
	var err error
	if _, ok := servers[r.Server]; r.Server != "" && !ok {
		err = fmt.Errorf("registries.%s.server %q: not a server of http.servers", name, r.Server)
	}
	return errors.Join(err, r.Retry.validate("registries."+name))
}

func (r Registries) public() map[string]any {
	return map[string]any{
		"maven": r.Maven.public(),
		"npm":   r.Npm.public(),
		"container": map[string]any{
			"provider": r.Container.Provider, "pull_wait": r.Container.PullWait.String(), "platform": r.Container.Platform,
		},
	}
}

func (r NpmRegistry) public() map[string]any {
	public := r.Registry.public()
	public["client"] = r.Client
	return public
}

func (r Registry) public() map[string]any {
	return map[string]any{"server": r.Server, "pull_wait": r.PullWait.String()}
}
