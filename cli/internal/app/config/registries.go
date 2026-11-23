package config

import (
	"errors"
	"fmt"
	"time"
)

// The container providers: the CLI the container sentences run.
const (
	ProviderDocker = "docker"
	ProviderPodman = "podman"
)

// Registries are where the package and image sentences look. They hold no secret: a
// registry's credentials are those of its http.servers entry, or the host's own.
type Registries struct {
	Maven     Registry          `mapstructure:"maven"`
	Npm       Registry          `mapstructure:"npm"`
	Container ContainerRegistry `mapstructure:"container"`
}

// Registry is a package registry.
type Registry struct {
	// Server names the http.servers entry that is the registry; empty, the public one.
	Server string `mapstructure:"server"`
	// PullWait is how long a package the registry does not have yet is waited for.
	PullWait time.Duration `mapstructure:"pull_wait"`
}

// ContainerRegistry is how images are read and containers run.
type ContainerRegistry struct {
	Provider string        `mapstructure:"provider"`
	PullWait time.Duration `mapstructure:"pull_wait"`
	// Platform is the os/arch whose image config the labels are read from.
	Platform string `mapstructure:"platform"`
}

func (r Registries) validate(servers map[string]Server) error {
	errs := []error{r.Maven.validate("maven", servers), r.Npm.validate("npm", servers)}
	if p := r.Container.Provider; p != ProviderDocker && p != ProviderPodman {
		errs = append(errs, fmt.Errorf("registries.container.provider %q is not %s or %s", p, ProviderDocker, ProviderPodman))
	}
	return errors.Join(errs...)
}

func (r Registry) validate(name string, servers map[string]Server) error {
	if _, ok := servers[r.Server]; r.Server != "" && !ok {
		return fmt.Errorf("registries.%s.server %q: not a server of http.servers", name, r.Server)
	}
	return nil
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

func (r Registry) public() map[string]any {
	return map[string]any{"server": r.Server, "pull_wait": r.PullWait.String()}
}
