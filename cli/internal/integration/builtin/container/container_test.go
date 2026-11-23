package container

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
)

// TestMain starts from a host with no engine variables, which a test sets as it needs.
func TestMain(m *testing.M) {
	for _, name := range clientEnv {
		_ = os.Unsetenv(name)
	}
	m.Run()
}

func command(binary string, args ...string) service.Command {
	return service.Command{Path: binary, Args: args}
}

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		args     []string
		want     []string
	}{
		{"docker without arguments", "docker", nil, []string{"run", "--rm", "--pull=always", "--quiet", "alpine:3"}},
		{"podman with arguments", "podman", []string{"echo", "hi"}, []string{"run", "--rm", "--pull=always", "--quiet", "alpine:3", "echo", "hi"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &MockBasedRunner{}
			want := service.RunResult{ExitCode: 3, Stdout: []byte("out")}
			r.On("Run", t.Context(), command(tt.provider, tt.want...)).Return(want, nil)
			c := New(tt.provider, "s1", r, func(func(context.Context) error) {})

			got, err := c.Run(t.Context(), "web", "alpine:3", tt.args)

			require.NoError(t, err)
			assert.Equal(t, want, got)
			r.AssertExpectations(t)
		})
	}
}

func TestRunFailsWhenTheProviderCannotStart(t *testing.T) {
	r := &MockBasedRunner{}
	r.On("Run", t.Context(), mockAny).Return(service.RunResult{}, errors.New("no docker"))
	c := New("docker", "s1", r, func(func(context.Context) error) {})

	_, err := c.Run(t.Context(), "web", "alpine:3", nil)

	require.ErrorContains(t, err, "container: ")
	assert.ErrorContains(t, err, "no docker")
}

func TestStart(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		alias    string
		want     []string
	}{
		{"docker", "docker", "web", []string{"run", "-d", "--pull=always", "--quiet", "--label", "sauron.scenario=s1", "--name", "sauron-s1-web", "alpine:3"}},
		{"podman with an alias that is no container name", "podman", "my web!", []string{"run", "-d", "--pull=always", "--quiet", "--label", "sauron.scenario=s1", "--name", "sauron-s1-my-web-", "alpine:3"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &MockBasedRunner{}
			r.On("Run", t.Context(), command(tt.provider, tt.want...)).Return(service.RunResult{Stdout: []byte("abc123\n")}, nil)
			var undo lifecycle.Undo
			c := New(tt.provider, "s1", r, undo.Push)

			err := c.Start(t.Context(), tt.alias, "alpine:3")

			require.NoError(t, err)
			r.AssertExpectations(t)
		})
	}
}

func TestStartFailure(t *testing.T) {
	tests := []struct {
		name string
		res  service.RunResult
		err  error
		want string
	}{
		{"cannot start", service.RunResult{}, errors.New("no docker"), "no docker"},
		{"non-zero exit", service.RunResult{ExitCode: 125, Stderr: []byte("pull denied")}, nil, "pull denied"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &MockBasedRunner{}
			r.On("Run", t.Context(), mockAny).Return(tt.res, tt.err).Once()
			var undo lifecycle.Undo
			c := New("docker", "s1", r, undo.Push)

			err := c.Start(t.Context(), "web", "alpine:3")

			require.ErrorContains(t, err, tt.want)
			require.NoError(t, undo.Run(t.Context(), lifecycle.UndoOptions{}))
			r.AssertNumberOfCalls(t, "Run", 1)
		})
	}
}

func TestStartRefusesAnAliasInUse(t *testing.T) {
	r := &MockBasedRunner{}
	r.On("Run", t.Context(), mockAny).Return(service.RunResult{}, nil).Once()
	c := New("docker", "s1", r, func(func(context.Context) error) {})
	require.NoError(t, c.Start(t.Context(), "web", "alpine:3"))

	err := c.Start(t.Context(), "web", "alpine:3")

	require.ErrorContains(t, err, `"web"`)
	r.AssertNumberOfCalls(t, "Run", 1)
}

func TestExec(t *testing.T) {
	r := &MockBasedRunner{}
	r.On("Run", t.Context(), command("docker", "run", "-d", "--pull=always", "--quiet", "--label", "sauron.scenario=s1", "--name", "sauron-s1-web", "alpine:3")).Return(service.RunResult{}, nil)
	want := service.RunResult{ExitCode: 1, Stderr: []byte("boom")}
	r.On("Run", t.Context(), command("docker", "exec", "sauron-s1-web", "ls", "-l")).Return(want, nil)
	c := New("docker", "s1", r, func(func(context.Context) error) {})
	require.NoError(t, c.Start(t.Context(), "web", "alpine:3"))

	got, err := c.Exec(t.Context(), "web", []string{"ls", "-l"})

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestExecUnknownAlias(t *testing.T) {
	r := &MockBasedRunner{}
	c := New("docker", "s1", r, func(func(context.Context) error) {})

	_, err := c.Exec(t.Context(), "db", []string{"ls"})

	require.ErrorContains(t, err, `"db"`)
	r.AssertNotCalled(t, "Run")
}

func TestCleanup(t *testing.T) {
	r := &MockBasedRunner{}
	start := func(name string) service.Command {
		return command("podman", "run", "-d", "--pull=always", "--quiet", "--label", "sauron.scenario=s1", "--name", name, "alpine:3")
	}
	r.On("Run", t.Context(), start("sauron-s1-a")).Return(service.RunResult{}, nil)
	r.On("Run", t.Context(), start("sauron-s1-b")).Return(service.RunResult{}, nil)
	r.On("Run", t.Context(), command("podman", "rm", "-f", "-v", "sauron-s1-b")).Return(service.RunResult{ExitCode: 1, Stderr: []byte("busy")}, nil).Once()
	r.On("Run", t.Context(), command("podman", "rm", "-f", "-v", "sauron-s1-a")).Return(service.RunResult{}, nil).Once()
	var undo lifecycle.Undo
	c := New("podman", "s1", r, undo.Push)
	require.NoError(t, c.Start(t.Context(), "a", "alpine:3"))
	require.NoError(t, c.Start(t.Context(), "b", "alpine:3"))

	err := undo.Run(t.Context(), lifecycle.UndoOptions{})

	require.ErrorContains(t, err, "busy")
	r.AssertCalled(t, "Run", t.Context(), command("podman", "rm", "-f", "-v", "sauron-s1-a"))
}

var mockAny = mock.Anything

func TestTheProviderIsPassedItsEngineVariables(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://docker:2376")
	t.Setenv("DOCKER_TLS_VERIFY", "1")
	t.Setenv("SAURON_TOKEN", "secret")
	env := []string{"DOCKER_HOST=tcp://docker:2376", "DOCKER_TLS_VERIFY=1"}
	withEnv := func(binary string, args ...string) service.Command {
		return service.Command{Path: binary, Args: args, Env: env}
	}
	r := &MockBasedRunner{}
	r.On("Run", t.Context(), withEnv("docker", "run", "--rm", "--pull=always", "--quiet", "alpine:3")).Return(service.RunResult{}, nil).Once()
	r.On("Run", t.Context(), withEnv("docker", "run", "-d", "--pull=always", "--quiet", "--label", "sauron.scenario=s1", "--name", "sauron-s1-web", "alpine:3")).Return(service.RunResult{}, nil).Once()
	r.On("Run", t.Context(), withEnv("docker", "exec", "sauron-s1-web", "ls")).Return(service.RunResult{}, nil).Once()
	r.On("Run", t.Context(), withEnv("docker", "rm", "-f", "-v", "sauron-s1-web")).Return(service.RunResult{}, nil).Once()
	var undo lifecycle.Undo
	c := New("docker", "s1", r, undo.Push)

	_, errRun := c.Run(t.Context(), "web", "alpine:3", nil)
	errStart := c.Start(t.Context(), "web", "alpine:3")
	_, errExec := c.Exec(t.Context(), "web", []string{"ls"})
	errUndo := undo.Run(t.Context(), lifecycle.UndoOptions{})

	require.NoError(t, errRun)
	require.NoError(t, errStart)
	require.NoError(t, errExec)
	require.NoError(t, errUndo)
	r.AssertExpectations(t)
}
