package process

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

// Builds a Runner with a grace short enough for a test to wait it out.
func newRunner(cfg config.Commands) *Runner {
	r := New(cfg, "SAURON", new(procgroup.Registry))
	r.terminationGrace = 100 * time.Millisecond
	return r
}

func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "script.sh")
	require.NoError(t, os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o700))
	return p
}

func pidIn(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	require.NoError(t, err)
	return pid
}

func cancelOnceWritten(ctx context.Context, path string, cancel context.CancelFunc, when chan<- time.Time) {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			when <- time.Now()
			return
		case <-tick.C:
			if b, err := os.ReadFile(path); err == nil && strings.HasSuffix(string(b), "\n") {
				when <- time.Now()
				cancel()
				return
			}
		}
	}
}

func gone(pid int) func() bool {
	return func() bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }
}

func TestRunnerRun(t *testing.T) {
	tests := []struct {
		name string
		body string
		want service.CommandResult
	}{
		{
			name: "each stream apart",
			body: "echo out; echo err >&2",
			want: service.CommandResult{Stdout: []byte("out\n"), Stderr: []byte("err\n")},
		},
		{
			name: "a non-zero exit is a result",
			body: "echo failing >&2; exit 3",
			want: service.CommandResult{ExitCode: 3, Stderr: []byte("failing\n")},
		},
		{
			name: "stdin is closed",
			body: "if read line; then echo read; else echo eof; fi",
			want: service.CommandResult{Stdout: []byte("eof\n")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRunner(config.Commands{MaxOutput: 1024})

			// Act
			got, err := r.Run(t.Context(), service.Command{Path: script(t, tt.body)})

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want.ExitCode, got.ExitCode)
			assert.Equal(t, string(tt.want.Stdout), string(got.Stdout))
			assert.Equal(t, string(tt.want.Stderr), string(got.Stderr))
		})
	}
}

func TestRunnerRunLeftoverChild(t *testing.T) {
	// Arrange
	pidFile := filepath.Join(t.TempDir(), "pid")
	r := newRunner(config.Commands{MaxOutput: 1024})
	cmd := service.Command{Path: script(t, `sleep 60 & echo $! > "$1"; echo done`), Args: []string{pidFile}}

	// Act
	got, err := r.Run(t.Context(), cmd)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, 0, got.ExitCode)
	assert.Equal(t, "done\n", string(got.Stdout))
	assert.Eventually(t, gone(pidIn(t, pidFile)), 2*time.Second, 10*time.Millisecond)
}

func TestRunnerRunArgumentsAndDirectory(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	r := newRunner(config.Commands{MaxOutput: 1024})
	cmd := service.Command{Path: script(t, `pwd -P; printf '[%s]' "$@"`), Args: []string{"a b", "", "c"}, Dir: dir}

	// Act
	got, err := r.Run(t.Context(), cmd)

	// Assert
	require.NoError(t, err)
	real, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	assert.Equal(t, real+"\n[a b][][c]", string(got.Stdout))
}

func TestRunnerRunEnvironment(t *testing.T) {
	base := map[string]string{"PATH": "/usr/bin:/bin", "HOME": "/home/u", "TMPDIR": "/tmp/u", "LANG": "C", "LC_ALL": "C"}
	tests := []struct {
		name    string
		host    map[string]string
		listed  []string
		command []string
		want    map[string]string
	}{
		{
			name: "only the allowlist of the host",
			host: map[string]string{"OTHER": "x"},
			want: base,
		},
		{
			name:   "a listed name set on the host",
			host:   map[string]string{"JAVA_HOME": "/opt/java"},
			listed: []string{"JAVA_HOME"},
			want:   with(base, "JAVA_HOME", "/opt/java"),
		},
		{
			name:   "a listed name not set on the host",
			listed: []string{"PROCESS_TEST_NEVER_SET"},
			want:   base,
		},
		{
			name:   "a name of the application's own, even if listed",
			host:   map[string]string{"SAURON_TOKEN": "secret", "sauron_lower": "secret"},
			listed: []string{"SAURON_TOKEN", "sauron_lower"},
			want:   base,
		},
		{
			name:    "the command's own variables",
			command: []string{"MODE=fast", "SAURON_TOKEN=secret"},
			want:    with(base, "MODE", "fast"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for k, v := range base {
				t.Setenv(k, v)
			}
			for k, v := range tt.host {
				t.Setenv(k, v)
			}
			r := newRunner(config.Commands{Environment: tt.listed, MaxOutput: 4096})

			// Act
			got, err := r.Run(t.Context(), service.Command{Path: "/usr/bin/env", Env: tt.command})

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, parseEnv(string(got.Stdout)))
		})
	}
}

func with(m map[string]string, k, v string) map[string]string {
	out := maps.Clone(m)
	out[k] = v
	return out
}

func parseEnv(s string) map[string]string {
	out := map[string]string{}
	for line := range strings.Lines(s) {
		k, v, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		out[k] = v
	}
	return out
}

func TestRunnerRunOutputAtTheLimit(t *testing.T) {
	// Arrange
	r := newRunner(config.Commands{MaxOutput: 10})

	// Act
	got, err := r.Run(t.Context(), service.Command{Path: script(t, "printf 0123456789; printf 0123456789 >&2")})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "0123456789", string(got.Stdout))
	assert.Equal(t, "0123456789", string(got.Stderr))
}

func TestRunnerRunOutputOverTheLimit(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantMsg string
	}{
		{name: "the output", body: "printf 0123456789X", wantMsg: "script.sh: the output is longer than execution.commands.max_output"},
		{name: "the error output", body: "printf 0123456789X >&2", wantMsg: "script.sh: the error output is longer than execution.commands.max_output"},
		{name: "an output that never ends", body: "while :; do echo 0123456789; done", wantMsg: "script.sh: the output is longer than execution.commands.max_output"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRunner(config.Commands{MaxOutput: 10})

			// Act
			_, err := r.Run(t.Context(), service.Command{Path: script(t, tt.body)})

			// Assert
			require.ErrorIs(t, err, errOutputTooLong)
			assert.ErrorContains(t, err, tt.wantMsg)
			assert.ErrorContains(t, err, "process: ")
		})
	}
}

func TestRunnerRunContextEnd(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "a child and its grandchild", body: `sleep 60 & echo $! > "$1"; wait`},
		{name: "a grandchild that ignores SIGTERM", body: `trap '' TERM; sleep 60 & echo $! > "$1"; wait`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			pidFile := filepath.Join(t.TempDir(), "pid")
			r := newRunner(config.Commands{MaxOutput: 1024})
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cancelled := make(chan time.Time, 1)
			go cancelOnceWritten(ctx, pidFile, cancel, cancelled)

			// Act
			_, err := r.Run(ctx, service.Command{Path: script(t, tt.body), Args: []string{pidFile}})

			// Assert
			require.ErrorIs(t, err, context.Canceled)
			assert.True(t, strings.HasPrefix(err.Error(), "process: "), err.Error())
			assert.Less(t, time.Since(<-cancelled), 2*time.Second)
			assert.Eventually(t, gone(pidIn(t, pidFile)), 2*time.Second, 10*time.Millisecond)
		})
	}
}

func TestRunnerRegistersItsGroup(t *testing.T) {
	// Arrange
	pidFile := filepath.Join(t.TempDir(), "pid")
	groups := new(procgroup.Registry)
	r := New(config.Commands{MaxOutput: 1024}, "SAURON", groups)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	registered := make(chan bool, 1)
	go func() {
		defer cancel()
		for !strings.HasSuffix(readFile(pidFile), "\n") && ctx.Err() == nil {
			time.Sleep(10 * time.Millisecond)
		}
		pid, _ := strconv.Atoi(strings.TrimSpace(readFile(pidFile)))
		registered <- groups.Registered(pid)
	}()

	// Act
	_, err := r.Run(ctx, service.Command{Path: script(t, `echo $$ > "$1"; exec sleep 60`), Args: []string{pidFile}})

	// Assert
	require.ErrorIs(t, err, context.Canceled)
	assert.True(t, <-registered, "registered while it runs")
	assert.False(t, groups.Registered(pidIn(t, pidFile)), "registered once it returned")
}

func readFile(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func TestRunnerRunCannotStart(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{name: "a missing file", path: filepath.Join(t.TempDir(), "missing"), wantErr: fs.ErrNotExist},
		{name: "a program not on PATH", path: "sauron-process-test-no-such-program", wantErr: exec.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRunner(config.Commands{MaxOutput: 1024})

			// Act
			_, err := r.Run(t.Context(), service.Command{Path: tt.path})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, "process: "+tt.path)
		})
	}
}
