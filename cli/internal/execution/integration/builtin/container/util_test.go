package container

import (
	"context"
	"errors"
	"testing"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var errBoom = errors.New("boom")

func newRunner(t *testing.T) *MockBasedRunner {
	t.Helper()
	r := &MockBasedRunner{}
	r.Test(t)
	t.Cleanup(func() { r.AssertExpectations(t) })
	return r
}

func noUndo(func(context.Context) error) {}

func command(binary string, args ...string) service.Command {
	return service.Command{Path: binary, Args: args}
}

func startArgs(label, name string) []string {
	return []string{"run", "-d", "--pull=always", "--quiet", "--label", scenarioLabel + "=" + label, "--name", name, "alpine:3"}
}
