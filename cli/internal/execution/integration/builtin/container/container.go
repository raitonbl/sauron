package container

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

const scenarioLabel = "sauron.scenario"

// The host's variables the provider's CLI needs to reach its engine. They go to the CLI only: the
// container gets none of the host's environment.
var cliEnvNames = []string{
	"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_CONFIG", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH",
	"CONTAINER_HOST", "CONTAINER_CONNECTION", "XDG_RUNTIME_DIR", "REGISTRY_AUTH_FILE",
}

var invalidName = regexp.MustCompile(`[^a-zA-Z0-9_.-]`)

// Reports a non-zero exit as a result, not an error.
type runner interface {
	Run(ctx context.Context, cmd service.Command) (service.CommandResult, error)
}

// Drives one scenario's containers through the provider's CLI; docker and podman take the same
// arguments, so the provider is only the binary's name. Not safe for concurrent use.
type Containers struct {
	binary               string
	scenarioID           string
	runner               runner
	containerNameByAlias map[string]string
	pushUndo             func(undo func(context.Context) error)
}

func New(binary, scenarioID string, r runner, pushUndo func(undo func(context.Context) error)) *Containers {
	return &Containers{binary: binary, scenarioID: scenarioID, runner: r, pushUndo: pushUndo, containerNameByAlias: map[string]string{}}
}

func (c *Containers) cliEnv() []string {
	var env []string
	for _, name := range cliEnvNames {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// Runs the image to completion, pulling it first, and removes the container. The pull is quiet: its
// progress would be the container's error output.
func (c *Containers) Run(ctx context.Context, image string, args []string) (service.CommandResult, error) {
	return c.runCLI(ctx, append([]string{"run", "--rm", "--pull=always", "--quiet", image}, args...))
}

func (c *Containers) Start(ctx context.Context, alias, image string) error {
	if _, ok := c.containerNameByAlias[alias]; ok {
		return fmt.Errorf("container: %q is already started", alias)
	}
	name := fmt.Sprintf("sauron-%s-%s", c.scenarioID, invalidName.ReplaceAllString(alias, "-"))
	res, err := c.runCLI(ctx, []string{"run", "-d", "--pull=always", "--quiet", "--label", scenarioLabel + "=" + c.scenarioID, "--name", name, image})
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("container: start %q from %q: exit code %d: %s", alias, image, res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	c.containerNameByAlias[alias] = name
	c.pushUndo(func(ctx context.Context) error { return c.remove(ctx, name) })
	return nil
}

func (c *Containers) Exec(ctx context.Context, alias string, args []string) (service.CommandResult, error) {
	name, ok := c.containerNameByAlias[alias]
	if !ok {
		return service.CommandResult{}, fmt.Errorf("container: %q is not started", alias)
	}
	return c.runCLI(ctx, append([]string{"exec", name}, args...))
}

func (c *Containers) remove(ctx context.Context, name string) error {
	res, err := c.runCLI(ctx, []string{"rm", "-f", "-v", name})
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("container: remove %q: exit code %d: %s", name, res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return nil
}

func (c *Containers) runCLI(ctx context.Context, args []string) (service.CommandResult, error) {
	res, err := c.runner.Run(ctx, service.Command{Path: c.binary, Args: args, Env: c.cliEnv()})
	if err != nil {
		return res, fmt.Errorf("container: %s %s: %w", c.binary, args[0], err)
	}
	return res, nil
}
