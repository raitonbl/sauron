package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/engine/executor"
)

// TestNew drives the root command as the binary does, from its arguments to its
// output, through the real graph on the operating system's filesystem.
func TestNew(t *testing.T) {
	t.Setenv("HECATE_LOG_LEVEL", "error")
	dir := t.TempDir()
	book := filepath.Join(dir, "smoke")
	require.NoError(t, os.MkdirAll(book, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(book, "deploy.feature"), []byte("Feature: x\n  Scenario: Deploy waits\n    Given a\n"), 0o600))
	cfg := filepath.Join(dir, "hecate.yaml")
	require.NoError(t, os.WriteFile(cfg, []byte("execution:\n  concurrency: 2\n"), 0o600))
	logs := filepath.Join(dir, "logs")
	tests := []struct {
		name      string
		args      []string
		want      []string
		wantFiles []string
		wantErr   string
	}{
		{name: "version", args: []string{"version"}, want: []string{"hecate 0.0.1-SNAPSHOT (abc)\n"}},
		{name: "version takes no argument", args: []string{"version", "extra"}, wantErr: `unknown command "extra"`},
		{name: "validate", args: []string{"validate", "--config", cfg, "--set", "log.level=error", book}, want: []string{"book smoke (" + book + "): valid"}},
		{name: "validate needs a path", args: []string{"validate"}, wantErr: "requires at least 1 arg(s)"},
		{
			name:      "run writes each scenario's log and fails with the skeleton engine",
			args:      []string{"run", "--config", cfg, "--output-dir", logs, book},
			want:      []string{executor.ErrNotImplemented.Error()},
			wantFiles: []string{filepath.Join(logs, "smoke", "deploy", "Deploy-waits.log")},
			wantErr:   errScenariosFailed.Error(),
		},
		{name: "run needs a path", args: []string{"run"}, wantErr: "requires at least 1 arg(s)"},
		{name: "a bad override fails the command by its own error", args: []string{"run", "--set", "no-equals", book}, wantErr: `config: override "no-equals" is not key=value`},
		{name: "a missing configuration file fails the command", args: []string{"validate", "--config", "/absent.yaml", book}, wantErr: "config: read /absent.yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer
			c := New("hecate", "0.0.1-SNAPSHOT", "abc")
			c.SetOut(&out)
			c.SetErr(&bytes.Buffer{})
			c.SetArgs(tt.args)

			// Act
			err := c.ExecuteContext(t.Context())

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
			for _, w := range tt.want {
				assert.Contains(t, out.String(), w)
			}
			for _, f := range tt.wantFiles {
				assert.FileExists(t, f)
			}
		})
	}
}
