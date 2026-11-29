package container

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
)

const scenarioLabel = "sauron.scenario"

// clientEnv are the host's variables the provider's CLI needs to reach its engine. They
// go to the CLI only: the container gets none of the host's environment.
var clientEnv = []string{
	"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH",
	"CONTAINER_HOST", "CONTAINER_CONNECTION", "XDG_RUNTIME_DIR", "REGISTRY_AUTH_FILE",
}

var invalidName = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)

// runner reports a non-zero exit as a result, not an error.
type runner interface {
	Run(ctx context.Context, cmd service.Command) (service.RunResult, error)
}

// Containers drives one scenario's containers through the provider's CLI. Docker and
// podman take the same arguments, so the provider is only the binary's name. Like the
// scenario it belongs to, it is not safe for concurrent use.
type Containers struct {
	binary   string
	scenario string
	runner   runner
	started  map[string]string
	push     func(undo func(context.Context) error)
}

// New returns the containers of the scenario, started with the provider's binary
// (docker or podman). Each container it starts is handed to push as its undo.
func New(binary, scenario string, r runner, push func(undo func(context.Context) error)) *Containers {
	return &Containers{binary: binary, scenario: scenario, runner: r, push: push, started: map[string]string{}}
}

// engineEnv is the engine variables the host has set.
func (c *Containers) engineEnv() []string {
	var env []string
	for _, name := range clientEnv {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// Run runs the image to completion, pulling it first, and removes the container. The pull
// is quiet: its progress would be the container's error output.
func (c *Containers) Run(ctx context.Context, image string, args []string) (service.RunResult, error) {
	return c.exec(ctx, append([]string{"run", "--rm", "--pull=always", "--quiet", image}, args...))
}

// Start starts the image detached under the alias, which Exec then names.
func (c *Containers) Start(ctx context.Context, alias, image string) error {
	if _, ok := c.started[alias]; ok {
		return fmt.Errorf("container: %q is already started", alias)
	}
	name := fmt.Sprintf("sauron-%s-%s", c.scenario, invalidName.ReplaceAllString(alias, "-"))
	res, err := c.exec(ctx, []string{"run", "-d", "--pull=always", "--quiet", "--label", scenarioLabel + "=" + c.scenario, "--name", name, image})
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("container: start %q from %q: exit code %d: %s", alias, image, res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	c.started[alias] = name
	c.push(func(ctx context.Context) error { return c.remove(ctx, name) })
	return nil
}

// Exec runs args in the container started under the alias.
func (c *Containers) Exec(ctx context.Context, alias string, args []string) (service.RunResult, error) {
	name, ok := c.started[alias]
	if !ok {
		return service.RunResult{}, fmt.Errorf("container: %q is not started", alias)
	}
	return c.exec(ctx, append([]string{"exec", name}, args...))
}

func (c *Containers) remove(ctx context.Context, name string) error {
	res, err := c.exec(ctx, []string{"rm", "-f", "-v", name})
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("container: remove %q: exit code %d: %s", name, res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return nil
}

func (c *Containers) exec(ctx context.Context, args []string) (service.RunResult, error) {
	res, err := c.runner.Run(ctx, service.Command{Path: c.binary, Args: args, Env: c.engineEnv()})
	if err != nil {
		return res, fmt.Errorf("container: %s %s: %w", c.binary, args[0], err)
	}
	return res, nil
}
