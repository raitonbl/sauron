package cmd

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/spf13/cobra"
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
		{name: "run is attached", args: []string{"run"}, want: "run", wantParent: "sauron"},
		{name: "validate is attached", args: []string{"validate"}, want: "validate", wantParent: "sauron"},
		{name: "show is attached", args: []string{"show"}, want: "show", wantParent: "sauron"},
		{name: "export is attached", args: []string{"export"}, want: "export", wantParent: "sauron"},
		{name: "show vocabulary is attached", args: []string{"show", "vocabulary"}, want: "vocabulary", wantParent: "show"},
		{name: "export vocabulary is attached", args: []string{"export", "vocabulary"}, want: "vocabulary", wantParent: "export"},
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

// feedOnOpen makes path a named pipe that gives content to reads readers in turn, and runs opened
// once the last one has opened it, so opened runs while that reader is reading. The function
// returned waits for the writer, first releasing it when nothing opened the pipe.
func feedOnOpen(t *testing.T, path, content string, reads int, opened func()) func() {
	t.Helper()
	require.NoError(t, syscall.Mkfifo(path, 0o600))
	done := make(chan struct{})
	go func() {
		defer close(done)
		feedPipe(path, content, reads, opened)
	}()
	return func() {
		for range reads {
			select {
			case <-done:
				return
			default:
			}
			if r, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
				_ = r.Close()
			}
		}
		<-done
	}
}

func feedPipe(path, content string, reads int, opened func()) {
	for i := range reads {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		if i == reads-1 {
			opened()
		}
		_, _ = f.WriteString(content)
		_ = f.Close()
	}
}

// TestNewWithDrain runs a feature file that is a named pipe, read first by the validation and
// then by the run, and closes the drain once the run opens it to parse it: while the run's use
// case runs.
func TestNewWithDrain(t *testing.T) {
	tests := []struct {
		name         string
		withDrain    bool
		wantErrOut   []string
		wantNoErrOut []string
		wantOut      string
		// wantDrainings is how many DRAINING lines are written: one at most, whatever the heartbeat.
		wantDrainings int
	}{
		{
			name:          "the option's drain reaches the run, which skips its scenarios as drained",
			withDrain:     true,
			wantErrOut:    []string{"sauron: DRAINING", "SKIPPED"},
			wantNoErrOut:  []string{"FAILED"},
			wantOut:       "1 skipped",
			wantDrainings: 1,
		},
		{
			name:         "without the option the run never drains",
			wantErrOut:   []string{"FAILED"},
			wantNoErrOut: []string{"DRAINING"},
			wantOut:      "1 failed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := newWorkspace(t)
			feature := filepath.Join(t.TempDir(), "deploy.feature")
			drain := make(chan struct{})
			var opts []Option
			if tt.withDrain {
				opts = append(opts, WithDrain(drain))
			}
			wait := feedOnOpen(t, feature, "Feature: x\n  Scenario: Deploy waits\n    Given the project \"group/x\"\n", 2, func() { close(drain) })
			root := New(build.Name, build.Version, build.Hash, opts...)

			// Act
			r := executeWithErr(t, root, "run", "--config", w.cfg, feature, filepath.Join(t.TempDir(), "report"))
			wait()

			// Assert
			require.ErrorIs(t, r.err, errScenariosFailed)
			for _, want := range tt.wantErrOut {
				assert.Contains(t, r.errOut, want)
			}
			for _, no := range tt.wantNoErrOut {
				assert.NotContains(t, r.errOut, no)
			}
			assert.Equal(t, tt.wantDrainings, strings.Count(r.errOut, "sauron: DRAINING"))
			assert.Contains(t, r.out, tt.wantOut)
		})
	}
}

// TestNewWithDrainOutsideARun runs a command of the test's own, which closes the drain and
// waits for its ctx, an hour at most, in a bubble.
func TestNewWithDrainOutsideARun(t *testing.T) {
	tests := []struct {
		name      string
		withDrain bool
		wantErr   error
		wantMsg   string
	}{
		{
			name:      "a drain closed outside a run cancels the command",
			withDrain: true,
			wantErr:   context.Canceled,
			wantMsg:   "context canceled",
		},
		{
			name: "without the option nothing cancels the command",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				drain := make(chan struct{})
				var opts []Option
				if tt.withDrain {
					opts = append(opts, WithDrain(drain))
				}
				root := New(build.Name, build.Version, build.Hash, opts...)
				root.AddCommand(&cobra.Command{
					Use: "wait",
					RunE: func(c *cobra.Command, _ []string) error {
						close(drain)
						select {
						case <-c.Context().Done():
							return context.Cause(c.Context())
						case <-time.After(time.Hour):
							return nil
						}
					},
				})
				root.SetArgs([]string{"wait"})
				root.SetOut(io.Discard)
				root.SetErr(io.Discard)

				// Act
				err := root.ExecuteContext(t.Context())

				// Assert
				if tt.wantErr == nil {
					assert.NoError(t, err)
					return
				}
				assert.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
			})
		})
	}
}

// TestNewMasksSecrets fails each command that loads the configuration on a directory named
// after the configured token.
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
				return []string{"run", "--config", cfg, secretDir + "/a.feature", secretDir + "/report"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "validate: discovery: stat ***/a.feature: no such file or directory",
		},
		{
			name: "validate",
			args: func(cfg, secretDir string) []string {
				return []string{"validate", "--config", cfg, secretDir + "/a.feature"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "validate: discovery: stat ***/a.feature: no such file or directory",
		},
		{
			name: "export vocabulary",
			args: func(cfg, secretDir string) []string {
				return []string{"export", "vocabulary", "--config", cfg, "--format", "json", secretDir + "/v.json"}
			},
			wantErr: fs.ErrNotExist,
			wantMsg: "write ***/v.json: open ***/v.json: no such file or directory",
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
			r := executeWithErr(t, root, tt.args(filepath.Base(cfg), token)...)

			// Assert
			require.ErrorIs(t, r.err, tt.wantErr)
			assert.EqualError(t, r.err, tt.wantMsg)
			assert.Equal(t, "Error: "+tt.wantMsg+"\n", r.errOut)
		})
	}
}
