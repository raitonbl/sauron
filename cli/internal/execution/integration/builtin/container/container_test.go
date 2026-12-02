package container

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

// Starts from a host with no engine variables, which a test sets as it needs.
func TestMain(m *testing.M) {
	for _, name := range cliEnvNames {
		_ = os.Unsetenv(name)
	}
	m.Run()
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
			// Arrange
			r := newRunner(t)
			want := service.CommandResult{ExitCode: 3, Stdout: []byte("out")}
			r.On("Run", t.Context(), command(tt.provider, tt.want...)).Return(want, nil).Once()
			c := New(tt.provider, "s1", r, noUndo)

			// Act
			got, err := c.Run(t.Context(), "alpine:3", tt.args)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, want, got)
		})
	}
}

func TestRunFailsWhenTheProviderCannotStart(t *testing.T) {
	// Arrange
	r := newRunner(t)
	r.On("Run", t.Context(), mock.Anything).Return(service.CommandResult{}, errBoom).Once()
	c := New("docker", "s1", r, noUndo)

	// Act
	_, err := c.Run(t.Context(), "alpine:3", nil)

	// Assert
	require.ErrorIs(t, err, errBoom)
	assert.EqualError(t, err, "container: docker run: boom")
}

func TestStart(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		alias    string
		want     []string
	}{
		{"docker", "docker", "web", startArgs("s1", "sauron-s1-web")},
		{"podman with an alias that is no container name", "podman", "my web!", startArgs("s1", "sauron-s1-my-web-")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRunner(t)
			r.On("Run", t.Context(), command(tt.provider, tt.want...)).Return(service.CommandResult{Stdout: []byte("abc123\n")}, nil).Once()
			c := New(tt.provider, "s1", r, noUndo)

			// Act
			err := c.Start(t.Context(), tt.alias, "alpine:3")

			// Assert
			require.NoError(t, err)
		})
	}
}

func TestStartFailure(t *testing.T) {
	tests := []struct {
		name    string
		res     service.CommandResult
		err     error
		wantErr error
		wantMsg string
	}{
		{name: "cannot start", err: errBoom, wantErr: errBoom, wantMsg: "container: docker run: boom"},
		{name: "non-zero exit", res: service.CommandResult{ExitCode: 125, Stderr: []byte("pull denied")}, wantMsg: `container: start "web" from "alpine:3": exit code 125: pull denied`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRunner(t)
			r.On("Run", t.Context(), mock.Anything).Return(tt.res, tt.err).Once()
			var undo lifecycle.UndoStack
			c := New("docker", "s1", r, undo.Push)

			// Act
			err := c.Start(t.Context(), "web", "alpine:3")

			// Assert
			require.EqualError(t, err, tt.wantMsg)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
			require.NoError(t, undo.Run(t.Context(), lifecycle.UndoOptions{}), "nothing was started, so nothing is removed")
		})
	}
}

func TestStartRefusesAnAliasInUse(t *testing.T) {
	// Arrange
	r := newRunner(t)
	r.On("Run", t.Context(), mock.Anything).Return(service.CommandResult{}, nil).Once()
	c := New("docker", "s1", r, noUndo)
	require.NoError(t, c.Start(t.Context(), "web", "alpine:3"))

	// Act
	err := c.Start(t.Context(), "web", "alpine:3")

	// Assert
	assert.EqualError(t, err, `container: "web" is already started`)
}

func TestExec(t *testing.T) {
	// Arrange
	r := newRunner(t)
	r.On("Run", t.Context(), command("docker", startArgs("s1", "sauron-s1-web")...)).Return(service.CommandResult{}, nil).Once()
	want := service.CommandResult{ExitCode: 1, Stderr: []byte("boom")}
	r.On("Run", t.Context(), command("docker", "exec", "sauron-s1-web", "ls", "-l")).Return(want, nil).Once()
	c := New("docker", "s1", r, noUndo)
	require.NoError(t, c.Start(t.Context(), "web", "alpine:3"))

	// Act
	got, err := c.Exec(t.Context(), "web", []string{"ls", "-l"})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestExecUnknownAlias(t *testing.T) {
	// Arrange
	c := New("docker", "s1", newRunner(t), noUndo)

	// Act
	_, err := c.Exec(t.Context(), "db", []string{"ls"})

	// Assert
	assert.EqualError(t, err, `container: "db" is not started`)
}

func TestCleanup(t *testing.T) {
	// Arrange
	r := newRunner(t)
	r.On("Run", t.Context(), command("podman", startArgs("s1", "sauron-s1-a")...)).Return(service.CommandResult{}, nil).Once()
	r.On("Run", t.Context(), command("podman", startArgs("s1", "sauron-s1-b")...)).Return(service.CommandResult{}, nil).Once()
	r.On("Run", t.Context(), command("podman", "rm", "-f", "-v", "sauron-s1-b")).Return(service.CommandResult{ExitCode: 1, Stderr: []byte("busy")}, nil).Once()
	r.On("Run", t.Context(), command("podman", "rm", "-f", "-v", "sauron-s1-a")).Return(service.CommandResult{}, nil).Once()
	var undo lifecycle.UndoStack
	c := New("podman", "s1", r, undo.Push)
	require.NoError(t, c.Start(t.Context(), "a", "alpine:3"))
	require.NoError(t, c.Start(t.Context(), "b", "alpine:3"))

	// Act
	err := undo.Run(t.Context(), lifecycle.UndoOptions{})

	// Assert
	assert.ErrorContains(t, err, "busy")
}

func TestTheProviderIsPassedItsEngineVariables(t *testing.T) {
	// Arrange
	t.Setenv("DOCKER_HOST", "tcp://docker:2376")
	t.Setenv("DOCKER_TLS_VERIFY", "1")
	t.Setenv("SAURON_TOKEN", "secret")
	withEnv := func(binary string, args ...string) service.Command {
		return service.Command{Path: binary, Args: args, Env: []string{"DOCKER_HOST=tcp://docker:2376", "DOCKER_TLS_VERIFY=1"}}
	}
	r := newRunner(t)
	r.On("Run", t.Context(), withEnv("docker", "run", "--rm", "--pull=always", "--quiet", "alpine:3")).Return(service.CommandResult{}, nil).Once()
	r.On("Run", t.Context(), withEnv("docker", startArgs("s1", "sauron-s1-web")...)).Return(service.CommandResult{}, nil).Once()
	r.On("Run", t.Context(), withEnv("docker", "exec", "sauron-s1-web", "ls")).Return(service.CommandResult{}, nil).Once()
	r.On("Run", t.Context(), withEnv("docker", "rm", "-f", "-v", "sauron-s1-web")).Return(service.CommandResult{}, nil).Once()
	var undo lifecycle.UndoStack
	c := New("docker", "s1", r, undo.Push)

	// Act
	_, errRun := c.Run(t.Context(), "alpine:3", nil)
	errStart := c.Start(t.Context(), "web", "alpine:3")
	_, errExec := c.Exec(t.Context(), "web", []string{"ls"})
	errUndo := undo.Run(t.Context(), lifecycle.UndoOptions{})

	// Assert
	require.NoError(t, errRun)
	require.NoError(t, errStart)
	require.NoError(t, errExec)
	require.NoError(t, errUndo)
}
