// Package integration runs the built sauron binary as a user would. SAURON_BINARY
// names it; by default ../cli/bin/sauron, which `make cli/build` produces.
package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The fixtures: a book is a folder holding many feature files, under testdata/book/<name>;
// a singleton is one feature file on its own, under testdata/singleton.
const (
	bookSmoke       = "testdata/book/smoke"
	singletonBroken = "testdata/singleton/broken.feature"
	// unreachable is a configuration whose repository is a local port nothing listens on.
	unreachable = "testdata/sauron.yaml"
)

func binary(t *testing.T) string {
	t.Helper()
	path := os.Getenv("SAURON_BINARY")
	if path == "" {
		path = filepath.Join("..", "cli", "bin", "sauron")
	}
	abs, err := filepath.Abs(path)
	require.NoError(t, err)
	_, err = os.Stat(abs)
	require.NoError(t, err, "no sauron binary at %s: run `make cli/build` or set SAURON_BINARY", abs)
	return abs
}

func sauron(t *testing.T, args ...string) (string, error) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), binary(t), args...).CombinedOutput()
	return string(out), err
}

func TestVersion(t *testing.T) {
	out, err := sauron(t, "version")
	require.NoError(t, err, out)
	assert.Regexp(t, `^\S+ \S+ \(\S+\)\n$`, out)
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    []string
		wantErr bool
	}{
		{
			name: "a book: each of its feature files",
			args: []string{"validate", bookSmoke},
			want: []string{"ok       " + bookSmoke + "/merge_request.feature", "ok       " + bookSmoke + "/release.feature"},
		},
		{
			name: "one feature of a book given directly",
			args: []string{"validate", bookSmoke + "/release.feature"},
			want: []string{"ok       " + bookSmoke + "/release.feature (1 scenarios)"},
		},
		{
			name:    "singleton feature with a syntax error",
			args:    []string{"validate", singletonBroken},
			want:    []string{"invalid  " + singletonBroken},
			wantErr: true,
		},
		{
			name:    "one path only",
			args:    []string{"validate", bookSmoke, singletonBroken},
			want:    []string{"accepts 1 arg(s), received 2"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := sauron(t, tt.args...)
			if tt.wantErr {
				require.Error(t, err, out)
			} else {
				require.NoError(t, err, out)
			}
			for _, w := range tt.want {
				assert.Contains(t, out, w)
			}
		})
	}
}

func TestRunWritesOneLogPerScenario(t *testing.T) {
	dir := t.TempDir()

	out, err := sauron(t, "run", "--config", unreachable, bookSmoke, "--output-dir", dir)

	// The repository is unreachable, so every scenario fails.
	require.Error(t, err, out)
	assert.FileExists(t, filepath.Join(dir, "smoke", "merge_request", "Deploy-waits-for-a-manual-trigger.log"))
	assert.FileExists(t, filepath.Join(dir, "smoke", "release", "Release-publishes-the-version-from-the-commit.log"))
}
