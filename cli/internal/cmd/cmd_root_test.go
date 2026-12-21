package cmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		want       string
		wantParent string
	}{
		{name: "serve is attached", args: []string{"serve"}, want: "serve", wantParent: "sauron"},
		{name: "run is attached", args: []string{"run"}, want: "run", wantParent: "sauron"},
		{name: "check is attached", args: []string{"check"}, want: "check", wantParent: "sauron"},
		{name: "export is attached", args: []string{"export"}, want: "export", wantParent: "sauron"},
		{name: "get vocabulary is attached", args: []string{"get", "vocabulary"}, want: "vocabulary", wantParent: "get"},
		{name: "export commands is attached", args: []string{"export", "commands"}, want: "commands", wantParent: "export"},
		{name: "export configuration is attached", args: []string{"export", "configuration"}, want: "configuration", wantParent: "export"},
		{name: "version is attached", args: []string{"version"}, want: "version", wantParent: "sauron"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			c, _, err := root.Find(tt.args)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, c.Name())
			assert.Equal(t, tt.wantParent, c.Parent().Name())
		})
	}
}

func TestNewHasNoVocabularyCommand(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "vocabulary", args: []string{"vocabulary"}},
		{name: "vocab", args: []string{"vocab"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			c, _, err := root.Find(tt.args)

			// Assert
			assert.Same(t, root, c)
			assert.ErrorContains(t, err, `unknown command "`+tt.args[0]+`"`)
		})
	}
}

// Makes path a named pipe that gives content to reads readers in turn, and runs opened once the last one has its
// content, so opened runs while that reader waits for the end. The function returned waits for the feeder, first
// standing in as a reader when nothing read the pipe.
func feedOnOpen(t *testing.T, path, content string, reads int, opened func()) func() {
	t.Helper()
	w, err := newPipe(path)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		feedPipe(w, path, content, reads, opened)
	}()
	return func() {
		for {
			fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
			finished := false
			select {
			case <-done:
				finished = true
			case <-time.After(10 * time.Millisecond):
			}
			if err == nil {
				_ = syscall.Close(fd)
			}
			if finished {
				return
			}
		}
	}
}

// The parser opens a pipe without waiting for a writer and reads one that has none as empty, so a writer holds every
// pipe before it is at path, and writes once a reader opened it: before, the write fails. A reader that has its content
// still holds the pipe until it sees the end, so the next pipe replaces path before the writer closes.
func feedPipe(w *os.File, path, content string, reads int, opened func()) {
	for i := 0; ; i++ {
		if err := writeOnceRead(w, content); err != nil {
			break
		}
		if i == reads-1 {
			opened()
			break
		}
		next, err := newPipe(path)
		if err != nil {
			break
		}
		_ = w.Close()
		w = next
	}
	_ = w.Close()
}

func writeOnceRead(w *os.File, content string) error {
	for {
		_, err := w.WriteString(content)
		if !errors.Is(err, syscall.EPIPE) {
			return err
		}
		time.Sleep(time.Millisecond)
	}
}

// A writer's open waits for a reader, so a reader opens the pipe for it and leaves.
func newPipe(path string) (*os.File, error) {
	next := path + ".next"
	if err := syscall.Mkfifo(next, 0o600); err != nil {
		return nil, err
	}
	r, err := os.OpenFile(next, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	w, err := os.OpenFile(next, os.O_WRONLY, 0)
	_ = r.Close()
	if err != nil {
		return nil, err
	}
	if err := os.Rename(next, path); err != nil {
		_ = w.Close()
		return nil, err
	}
	return w, nil
}

// The feature file is a named pipe, read by the validation and then by the run: the drain closes once the run opens
// it, while the run use case executes. No signal drains a run: it still runs every scenario.
func TestNewRunNeverDrains(t *testing.T) {
	// Arrange
	w := newWorkspace(t)
	feature := filepath.Join(t.TempDir(), "deploy.feature")
	drain := make(chan struct{})
	var state ProcessState
	var during Activity
	wait := feedOnOpen(t, feature, "Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n", 2, func() {
		during = state.Activity()
		close(drain)
	})
	root := New(build.Name, build.Version, build.Hash, WithDrain(drain, &state))

	// Act
	r := executeWithErrOut(t, root, "run", "--config", w.cfg, "--name", "x", "-d", feature)
	wait()

	// Assert
	require.ErrorIs(t, r.err, errScenariosFailed)
	assert.Equal(t, Idle, during)
	assert.Equal(t, Idle, state.Activity())
	assert.Contains(t, r.out, "FAILED")
	assert.NotContains(t, r.out+r.errOut, "DRAINING")
	assert.Contains(t, r.out, "1 failed")
}

// Each command fails on a directory named after the configured token, so its error would show the
// token.
func TestNewMasksSecrets(t *testing.T) {
	const token = "s3cr3t-token"
	tests := []struct {
		name    string
		args    func(cfg, secretDir string) []string
		wantErr error
		wantMsg string
	}{
		{
			name: "run",
			args: func(cfg, secretDir string) []string {
				return []string{"run", "--config", cfg, "--name", "x", "-d", secretDir + "/a.feature"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "project: stat ***/a.feature: no such file or directory",
		},
		{
			name: "check",
			args: func(cfg, secretDir string) []string {
				return []string{"check", "--config", cfg, "-d", secretDir + "/a.feature"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "project: stat ***/a.feature: no such file or directory",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("SAURON_REPOSITORY_TOKEN", token)
			cfg := writeConfig(t, specTokenless)
			t.Chdir(filepath.Dir(cfg))
			root := New(build.Name, build.Version, build.Hash)

			// Act
			r := executeWithErrOut(t, root, tt.args(filepath.Base(cfg), token)...)

			// Assert
			require.ErrorIs(t, r.err, tt.wantErr)
			assert.EqualError(t, r.err, tt.wantMsg)
			assert.Equal(t, "Error: "+tt.wantMsg+"\n", r.errOut)
		})
	}
}

func TestNewRootServesNothing(t *testing.T) {
	// Arrange
	root := New(build.Name, build.Version, build.Hash)

	// Act
	out, err := executeCommand(t, root)

	// Assert
	require.NoError(t, err)
	assert.Nil(t, root.RunE)
	assert.Contains(t, out, "sauron serve starts the web app")
}

func TestNewRootRefuses(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantMsg string
	}{
		{name: "--parameter is not a flag of the root", args: []string{"--parameter", "a=b"}, wantMsg: "unknown flag: --parameter"},
		{name: "the server's flags are serve's", args: []string{"--port", "7000"}, wantMsg: "unknown flag: --port"},
		{name: "a refused flag names the commands that take it", args: []string{"check", "--port", "7000"}, wantMsg: "unknown flag: --port: sauron check does not take it; sauron mcp, sauron serve does"},
		{name: "a refused shorthand names them too", args: []string{"export", "vocabulary", "-x"}, wantMsg: "unknown shorthand flag: 'x' in -x"},
		{name: "a flag no command takes is as cobra says", args: []string{"check", "--nope"}, wantMsg: "unknown flag: --nope"},
		{name: "a positional argument", args: []string{"extra"}, wantMsg: `unknown command "extra" for "sauron"`},
		{name: "the root's flags are not persistent", args: []string{"check", "--repository-url", "x"}, wantMsg: "unknown flag: --repository-url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			_, err := executeCommand(t, root, tt.args...)

			// Assert
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestNewRootFlagsStayOnTheRoot(t *testing.T) {
	// Arrange
	root := New(build.Name, build.Version, build.Hash)

	// Act
	out, err := executeCommand(t, root, "serve", "--help")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(out, "--repository-url"))
}

func TestAGroupRefusesACommandItDoesNotHave(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "a removed command", args: []string{"export", "vocabulary"}, wantErr: `unknown command "vocabulary" for "sauron export"`},
		{name: "a typo", args: []string{"get", "projetcs"}, wantErr: `unknown command "projetcs" for "sauron get"`},
		{name: "no command prints the help", args: []string{"get"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			r := executeWithErrOut(t, root, tt.args...)

			// Assert
			if tt.wantErr == "" {
				require.NoError(t, r.err)
				assert.Contains(t, r.out, "Available Commands:")
				return
			}
			require.EqualError(t, r.err, tt.wantErr)
			assert.Equal(t, KindUsage, KindOf(r.err))
		})
	}
}
