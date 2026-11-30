package cmd

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsUsage(t *testing.T) {
	const token = "s3cr3t-token"
	tests := []struct {
		name    string
		act     func(t *testing.T) error
		want    bool
		wantMsg string
	}{
		{
			name:    "a flag that does not exist",
			act:     func(t *testing.T) error { return executeNew(t, "--no-such-flag") },
			want:    true,
			wantMsg: "unknown flag: --no-such-flag",
		},
		{
			name:    "an unknown command",
			act:     func(t *testing.T) error { return executeNew(t, "nope") },
			want:    true,
			wantMsg: `unknown command "nope"`,
		},
		{
			name:    "too few arguments",
			act:     func(t *testing.T) error { return executeNew(t, "run", "x") },
			want:    true,
			wantMsg: "accepts 2 arg(s), received 1",
		},
		{
			name:    "--refresh 0",
			act:     func(t *testing.T) error { return executeNew(t, "run", "--refresh", "0", "a", "b") },
			want:    true,
			wantMsg: errRefresh.Error(),
		},
		{
			name: "a configuration file that does not exist",
			act: func(t *testing.T) error {
				return executeNew(t, "validate", "--config", filepath.Join(t.TempDir(), "absent.yaml"), "x")
			},
			want:    true,
			wantMsg: "config: read ",
		},
		{
			name: "an invalid collection",
			act: func(t *testing.T) error {
				w := newValidWorkspace(t)
				return executeNew(t, "validate", "--config", w.cfg, w.undefined)
			},
			want:    false,
			wantMsg: errInvalidFeatures.Error(),
		},
		{
			name: "a failure the application masked",
			act: func(t *testing.T) error {
				t.Setenv("SAURON_REPOSITORY_TOKEN", token)
				cfg := writeConfig(t, specTokenless)
				t.Chdir(filepath.Dir(cfg))
				return executeNew(t, "validate", "--config", filepath.Base(cfg), token+"/a.feature")
			},
			want:    false,
			wantMsg: "stat ***/a.feature",
		},
		{
			name: "version on a broken writer",
			act: func(t *testing.T) error {
				_, out := io.Pipe()
				require.NoError(t, out.Close())
				root := New(build.Name, build.Version, build.Hash)
				root.SetOut(out)
				root.SetErr(io.Discard)
				root.SetArgs([]string{"version"})
				return root.ExecuteContext(t.Context())
			},
			want:    false,
			wantMsg: "print version: " + io.ErrClosedPipe.Error(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.act(t)

			// Act
			got := IsUsage(err)

			// Assert
			assert.Equal(t, tt.want, got)
			assert.ErrorContains(t, err, tt.wantMsg)
			assert.NotContains(t, err.Error(), token)
		})
	}
}

// executeNew runs the root command New builds on args, as the binary would, and returns its error.
func executeNew(t *testing.T, args ...string) error {
	t.Helper()
	return executeWithErr(t, New(build.Name, build.Version, build.Hash), args...).err
}
