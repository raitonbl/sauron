package config

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// The container providers: the CLI the container sentences run.
const (
	ProviderDocker = "docker"
	ProviderPodman = "podman"
)

// The npm clients whose configuration files the npm registry is read from.
const (
	ClientAuto = "auto"
	ClientNpm  = "npm"
	ClientPnpm = "pnpm"
	ClientYarn = "yarn"
)

// Registries are where the package and image sentences look. They hold no secret: a
// registry's credentials are those of its http.servers entry, or the host's own.
type Registries struct {
	Maven     Registry          `mapstructure:"maven"`
	Npm       NpmRegistry       `mapstructure:"npm"`
	Container ContainerRegistry `mapstructure:"container"`
}

// Registry is a package registry.
type Registry struct {
	// Server names the http.servers entry that is the registry; empty, the public one.
	Server string `mapstructure:"server"`
	// PullWait is how long a package the registry does not have yet is waited for.
	PullWait time.Duration `mapstructure:"pull_wait"`
}

// NpmRegistry is the npm registry, which npm, pnpm and Yarn share.
type NpmRegistry struct {
	Registry `mapstructure:",squash"`
	// Client is whose configuration files are read when Server is empty: one client's, or
	// every client's under auto.
	Client string `mapstructure:"client"`
}

// ContainerRegistry is how images are read and containers run.
type ContainerRegistry struct {
	Provider string        `mapstructure:"provider"`
	PullWait time.Duration `mapstructure:"pull_wait"`
	// Platform is the os/arch whose image config the labels are read from.
	Platform string `mapstructure:"platform"`
}

func (r Registries) validate(servers map[string]Server) error {
	errs := []error{r.Maven.validate("maven", servers), r.Npm.validate(servers)}
	if p := r.Container.Provider; p != ProviderDocker && p != ProviderPodman {
		errs = append(errs, fmt.Errorf("registries.container.provider %q is not %s or %s", p, ProviderDocker, ProviderPodman))
	}
	return errors.Join(errs...)
}

// validate takes no client for auto, as the defaults would have set it.
func (r NpmRegistry) validate(servers map[string]Server) error {
	err := r.Registry.validate("npm", servers)
	if !slices.Contains([]string{"", ClientAuto, ClientNpm, ClientPnpm, ClientYarn}, r.Client) {
		err = errors.Join(err, fmt.Errorf("registries.npm.client %q is not %s, %s, %s or %s", r.Client, ClientAuto, ClientNpm, ClientPnpm, ClientYarn))
	}
	return err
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

func (r NpmRegistry) public() map[string]any {
	public := r.Registry.public()
	public["client"] = r.Client
	return public
}

func (r Registry) public() map[string]any {
	return map[string]any{"server": r.Server, "pull_wait": r.PullWait.String()}
}
